// Package handler glues slackproto + router + acpclient: it turns inbound
// Slack events into ACP prompts and streams the agent's session updates
// back into a Slack thread message.
package handler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/slack-go/slack"

	"github.com/kfet/acp-kit/client"
	"github.com/kfet/acp-kit/convo"
	"github.com/kfet/acp-kit/interject"
	kitlog "github.com/kfet/acp-kit/log"
	"github.com/kfet/slack-acp/internal/journal"
	"github.com/kfet/slack-acp/internal/ratelimit"
	"github.com/kfet/slack-acp/internal/router"
	"github.com/kfet/slack-acp/internal/slackproto"
	"github.com/kfet/slack-acp/internal/statusline"
)

// Config configures the handler.
type Config struct {
	Router            *router.Router
	API               *slack.Client
	AllowedUserIDs    map[string]struct{}
	AllowedChannelIDs map[string]struct{}
	// OwnerUserIDs may run operator commands (!fir, !run, !skills,
	// !update, !login …). Empty: nobody may.
	OwnerUserIDs map[string]struct{}
	// NoProgressTimeout cuts a turn that has stopped making progress:
	// no agent output and no tool-call activity for this long. It is a
	// WEDGE guard, not a working bound — a legitimately long tool call
	// keeps resetting it, so a turn that is working is never cut.
	// Default 2m.
	NoProgressTimeout time.Duration
	// TurnCeiling is an OPT-IN absolute cap on one turn, enforced
	// regardless of progress. 0 (the default) means no ceiling: a turn
	// that keeps making progress runs as long as it needs.
	TurnCeiling time.Duration
	// Ambient enables forwarding of non-DM thread replies to threads
	// the bot is already part of. When false, only @-mentions and DMs
	// trigger responses.
	Ambient bool
	// Backfill enables catching up on missed messages via
	// conversations.replies when a gap is detected.
	Backfill bool
	// BackfillMaxMessages caps how many historical messages to fetch
	// when backfilling.
	BackfillMaxMessages int
	// SilentSentinel is the exact output string that signals the agent
	// has chosen not to reply.
	SilentSentinel string
	// HideThinking suppresses agent thought chunks from the Slack post
	// (the italic one-liners), mirroring poe-acp hide_thinking.
	HideThinking bool
	// SelfDrive is the escape-hatch state shared with slackproto. Nil
	// (the default) means the hatch is off and no self-drive event can
	// ever be admitted.
	SelfDrive *slackproto.SelfDrive
	// SelfDrivePerMinute caps how many hatch-accepted events the relay
	// will act on. 0 uses defaultSelfDrivePerMinute.
	SelfDrivePerMinute int
	// Now is the clock used by the self-drive rate cap. Injected by
	// tests; defaults to time.Now.
	Now func() time.Time
	// AgentPostsPerMinute caps the agent's `branch` tool tasks per
	// minute (each one posts a top-level message and starts a turn).
	// 0 uses defaultBranchesPerMinute.
	AgentPostsPerMinute int
	// FileClient downloads inbound attachments; it must authenticate as
	// the bot (see NewFileClient). Nil uses http.DefaultClient.
	FileClient *http.Client
	// MaxAttachmentBytes caps one inbound file. 0 uses
	// DefaultMaxAttachmentBytes.
	MaxAttachmentBytes int64
	// CatchupMaxAge: a missed message older than this is not answered
	// by the catch-up; its thread gets a one-line notice instead. 0
	// means no age bound.
	CatchupMaxAge time.Duration
	// CatchupTurns bounds how many catch-up turns run at once. 0 uses
	// DefaultCatchupTurns.
	CatchupTurns int
	// PerUserSessions is session_scope "thread_user": one agent session
	// per (thread, sender), replies @-mention the user they answer, and
	// a message supersedes only its sender's running turn.
	PerUserSessions bool
	// AgentCwd is cwd_mode "agent": the agent picks the cwd, and the
	// login commands are each sender's own rather than owner-only.
	AgentCwd bool
	// Interject opts into mid-turn quick replies (see interject.go).
	// The zero value is off.
	Interject interject.Config
}

// defaultBranchesPerMinute mirrors config's agent_posts_per_minute
// default.
const defaultBranchesPerMinute = 10

// Handler implements slackproto.Handler.
type Handler struct {
	cfg Config

	// dms records the DM channel ids seen, so an out-of-band post
	// (PostTo) knows not to @-mention the one human in a DM.
	dms sync.Map

	// convo is acp-kit's shared conversation core. It owns the chat
	// commands (`!model`, `!new`, `!stop`, `!status`, … — answered by the
	// relay, never sent to the agent, so they work even when the model
	// is broken), the sticky per-thread model override, the in-flight
	// turn registry (a follow-up in the same thread supersedes the
	// running turn) and the turn liveness bound.
	convo *convo.Manager

	// selfDrive rate-caps hatch events. Nil when the hatch is off.
	selfDrive *ratelimit.Bucket

	// branched marks "channel/ts" messages a :fork_and_knife: already
	// branched.
	branched markSet
	// branchRate caps the agent's `branch` tool tasks.
	branchRate *ratelimit.Bucket
	// bg tracks branch work running off the event loop.
	bg sync.WaitGroup

	// catchupSlots bounds concurrent catch-up turns.
	catchupSlots chan struct{}
	// liveTS maps a conversation to the ts of the newest live message
	// that started a turn there, so a catch-up turn never supersedes a
	// newer live one.
	liveTS sync.Map

	// ij answers messages that arrive mid-turn from a session fork. Nil
	// when interject is off.
	ij *interject.Interjector

	// titled maps a thread to its session last given a title (title.go);
	// chanNames caches channel id → name for those titles.
	titled    sync.Map
	chanNames sync.Map
	// titles tracks the turn-path retitles running in the background.
	titles sync.WaitGroup
}

// New constructs a handler.
func New(cfg Config) *Handler {
	if cfg.NoProgressTimeout <= 0 {
		cfg.NoProgressTimeout = 2 * time.Minute
	}
	h := &Handler{cfg: cfg, branchRate: ratelimit.New(cfg.AgentPostsPerMinute, defaultBranchesPerMinute, cfg.Now)}
	h.convo = mustConvo(h.newConvo())
	if cfg.Router != nil {
		ijCfg := cfg.Interject
		ijCfg.Logf = log.Printf
		h.ij = interject.New(cfg.Router.Agent(), ijCfg)
	}
	if cfg.CatchupTurns <= 0 {
		cfg.CatchupTurns = DefaultCatchupTurns
	}
	h.catchupSlots = make(chan struct{}, cfg.CatchupTurns)
	if cfg.SelfDrive.Enabled() {
		if cfg.SelfDrivePerMinute <= 0 {
			h.cfg.SelfDrivePerMinute = defaultSelfDrivePerMinute
		}
		h.selfDrive = ratelimit.New(h.cfg.SelfDrivePerMinute, defaultSelfDrivePerMinute, cfg.Now)
	}
	return h
}

// WaitIdle blocks until the handler has no in-flight prompts or ctx
// is done. Used by tests to synchronise on the inflight-empty
// transition without wall-clock polling; also useful for graceful
// shutdown paths.
func (h *Handler) WaitIdle(ctx context.Context) error {
	// Branch work goes first: it may still start a turn. Titles go
	// last: a turn may start one. On cancel a waiter goroutine outlives
	// the call until that work ends; it holds nothing.
	if err := waitGroup(ctx, &h.bg); err != nil {
		return err
	}
	return cmp.Or(h.convo.Active().WaitIdle(ctx), waitGroup(ctx, &h.titles))
}

// waitGroup waits for wg or ctx, whichever ends first.
func waitGroup(ctx context.Context, wg *sync.WaitGroup) error {
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SetAPI installs the Slack API client (used for posting/updating messages).
// Called by main after the slackproto.Client has been constructed.
func (h *Handler) SetAPI(api *slack.Client) { h.cfg.API = api }

// Handle is called by slackproto.Client for each inbound event.
func (h *Handler) Handle(ctx context.Context, ev slackproto.Event) {
	rec := handlerRecord(ev)
	key, text, ok := h.admit(ev, &rec, nil)
	if !ok {
		return
	}
	if ev.IsDM {
		h.dms.Store(ev.ChannelID, struct{}{})
	}
	// Relay commands are answered here and never reach the agent;
	// anything else starts a turn, superseding the thread's running one
	// (convo Supersede mode). The turn's real bound is the
	// progress-resetting liveness clock, armed inside run once the agent
	// is about to be prompted.
	conv := key.String()
	if h.interjectable(ev, conv, text) {
		rec.Decision, rec.Reason = journal.DecisionRun, journal.ReasonInterject
		journal.Log(rec)
		h.bg.Add(1)
		go func() {
			defer h.bg.Done()
			h.interject(ctx, ev, key, text)
		}()
		return
	}
	h.dispatch(ctx, ev, key, text, rec)
}

// dispatch hands an admitted message to convo: a relay command, or a
// turn that supersedes the thread's running one.
func (h *Handler) dispatch(ctx context.Context, ev slackproto.Event, key router.ConvKey, text string, rec journal.Record) {
	conv := key.String()
	res := h.convo.Dispatch(withOrigin(ctx, ev), convo.In{Conv: conv, Token: h.tokenOf(conv, ev), Text: text, Meta: ev})
	rec.Decision, rec.Reason = journal.DecisionRun, journal.ReasonPrompt
	switch {
	case res.Handled && h.ownerRefuses(ev, text):
		rec.Decision, rec.Reason = journal.DecisionDrop, journal.ReasonOwnerOnly
	case res.Handled:
		rec.Reason = journal.ReasonCommand
	default:
		h.liveTS.Store(key, ev.TS)
	}
	journal.Log(rec)
}

// handlerRecord starts the handler-stage journal record for ev.
func handlerRecord(ev slackproto.Event) journal.Record {
	return journal.Record{
		Stage:    journal.StageHandler,
		Path:     ev.JournalPath(),
		Channel:  ev.ChannelID,
		TS:       ev.TS,
		ThreadTS: ev.ThreadTS,
		User:     ev.UserID,
		Files:    len(ev.Files),
		CatchUp:  ev.CatchUp,
	}
}

// admit applies the handler's ingest gates to ev, recording a drop in
// rec. It returns the conversation and the trimmed text of an admitted
// event. summoned names threads that an earlier event of the same
// catch-up batch addressed the bot in; the ambient gate treats them as
// known. It is nil for a live event.
func (h *Handler) admit(ev slackproto.Event, rec *journal.Record, summoned map[router.ConvKey]bool) (router.ConvKey, string, bool) {
	drop := func(reason string) {
		rec.Decision, rec.Reason = journal.DecisionDrop, reason
		journal.Log(*rec)
	}
	// DEFENCE IN DEPTH — the relay must never act on its own message.
	//
	// slackproto refuses a self-authored event before it ever reaches
	// here, and that stays the primary guard. This is the backstop for
	// a future ingest path that forgets: the invariant must not depend
	// on which layer happened to notice. Deliberately placed BEFORE
	// the allowlist, because a populated allowlist must never be able
	// to reorder or widen it — that ordering is what the cross-layer
	// test pins.
	//
	// Self-drive is the one sanctioned exception: it is bot-authored
	// by definition, opt-in, sentinel-anchored, rate-capped, and
	// carries its own loop guards.
	if ev.BotUserID != "" && ev.UserID == ev.BotUserID && !ev.SelfDrive {
		drop(journal.ReasonBotAuthored)
		kitlog.Debugf("handler: drop self-authored ev in %s ts=%s", ev.ChannelID, ev.TS)
		return router.ConvKey{}, "", false
	}
	if !h.allowed(ev) {
		drop(journal.ReasonAllowlist)
		kitlog.Debugf("handler: drop ev from user=%s channel=%s (not allowed)", ev.UserID, ev.ChannelID)
		return router.ConvKey{}, "", false
	}
	text := strings.TrimSpace(ev.Text)
	if text == "" && len(ev.Files) == 0 {
		drop(journal.ReasonEmptyText)
		return router.ConvKey{}, "", false
	}
	key := router.ConvKey{ChannelID: ev.ChannelID, ThreadTS: ev.ThreadTS}

	// Pre-filter ambient thread replies: non-DM, non-@-mention messages
	// only get through if Ambient is enabled AND we're already in this
	// thread (summoned via a prior @-mention or DM). @-mentions and DMs
	// always get through.
	//
	// Backward compat: if BotUserID is not set (empty), skip the ambient
	// filter entirely (legacy tests / old slackproto code that doesn't
	// set this field).
	// Rate-cap the hatch before doing any work. Placed after the
	// allowlists so a refusal is only ever logged for an event that
	// would otherwise have run.
	if ev.SelfDrive && !h.admitSelfDrive(ev) {
		drop(journal.ReasonSelfDriveRateCap)
		return router.ConvKey{}, "", false
	}

	if ev.BotUserID != "" {
		if !addressed(ev) {
			// This is an ambient (non-summoning) thread reply. Only forward
			// if Ambient is enabled and we're already in this thread.
			if !h.cfg.Ambient || !(summoned[key] || h.cfg.Router.Known(key)) {
				drop(journal.ReasonAmbientUnknownThrd)
				kitlog.Debugf("handler: drop ambient reply in unknown thread %s", key)
				return router.ConvKey{}, "", false
			}
		}
	}

	return h.scoped(key, ev), text, true
}

// addressed reports whether ev summons the bot: a DM, an @-mention or
// a self-drive message, as opposed to an ambient thread reply.
//
// ev.IsMention is authoritative: the app_mention path strips the
// mention from Text, so the Contains check can never see it there. The
// Contains fallback is kept only for the message.* path and for legacy
// callers that populate Text but not the flag.
//
// A self-drive message is addressed *by its sentinel* — the hatch
// cannot rely on @-mentioning the bot, because 3a kills the app_mention
// twin.
func addressed(ev slackproto.Event) bool {
	mention := ev.IsMention || (ev.BotUserID != "" && strings.Contains(ev.Text, "<@"+ev.BotUserID+">"))
	return ev.IsDM || mention || ev.SelfDrive
}

func (h *Handler) allowed(ev slackproto.Event) bool {
	// A self-drive event is authored by the bot itself, which is never
	// in AllowedUserIDs — so the hatch bypasses the *user* gate, and
	// only that. The channel gate below still applies in full: the
	// hatch must never widen the relay's reach to a new channel.
	if len(h.cfg.AllowedUserIDs) > 0 && !ev.SelfDrive {
		if _, ok := h.cfg.AllowedUserIDs[ev.UserID]; !ok {
			return false
		}
	}
	if len(h.cfg.AllowedChannelIDs) > 0 {
		if _, ok := h.cfg.AllowedChannelIDs[ev.ChannelID]; !ok {
			return false
		}
	}
	return true
}

// backfillIfNeeded detects a gap in thread history and feeds the missed
// lines into the session as a *single* catch-up prompt before the live
// message is processed. It compares the incoming event's ts against the
// stored checkpoint (last_ts); on a gap it fetches the intervening
// replies via conversations.replies (bounded by BackfillMaxMessages)
// and injects them as context.
//
// Design notes:
//   - One consolidated prompt, not N. Firing one prompt per missed line
//     would trigger N full agent turns (and N potential replies). The
//     goal is context replenishment, so the missed lines are joined into
//     a single system-style catch-up message that asks the agent only to
//     absorb them silently.
//   - A discarding sink (never nil) receives any agent output for the
//     catch-up turn so it is not posted to Slack and cannot deadlock or
//     panic. The live message that follows installs the real sink.
func (h *Handler) backfillIfNeeded(ctx context.Context, ev slackproto.Event, key router.ConvKey) error {
	lastTS := h.cfg.Router.GetLastTS(key)
	if lastTS == "" {
		// No checkpoint yet — nothing to catch up on.
		return nil
	}
	// Slack is at-least-once: drop anything at or before the checkpoint.
	// (String comparison is valid: Slack ts are fixed-width
	// "<10-digit>.<6-digit>" decimals, so lexicographic == numeric order.)
	if ev.TS <= lastTS {
		return nil
	}
	params := &slack.GetConversationRepliesParameters{
		ChannelID: ev.ChannelID,
		Timestamp: ev.ThreadTS,
		Oldest:    lastTS,
		Inclusive: false,
		Limit:     h.cfg.BackfillMaxMessages,
	}
	msgs, _, _, err := h.cfg.API.GetConversationRepliesContext(ctx, params)
	if err != nil {
		return fmt.Errorf("conversations.replies: %w", err)
	}
	// Keep only genuine human replies strictly between the checkpoint and
	// the live message. Skip the live message itself (processed next),
	// bot messages, and edits/joins/etc (SubType != "").
	var lines []string
	newestTS := ""
	for _, m := range msgs {
		if m.Timestamp == ev.TS || m.BotID != "" || m.User == "" || m.SubType != "" {
			continue
		}
		if m.Timestamp <= lastTS || m.Timestamp >= ev.TS {
			continue
		}
		if line := h.formatBackfillMessage(ctx, m); line != "" {
			lines = append(lines, line)
			if m.Timestamp > newestTS {
				newestTS = m.Timestamp
			}
		}
	}
	if len(lines) == 0 {
		return nil
	}
	kitlog.Debugf("handler: backfilling %d missed messages in %s", len(lines), key)

	sess, err := h.cfg.Router.GetOrCreate(ctx, key, discardSink{})
	if err != nil {
		return fmt.Errorf("get session for backfill: %w", err)
	}
	catchup := "(thread catch-up — you were offline; absorb these missed messages silently, do not reply)\n" +
		strings.Join(lines, "\n")

	sess.Mu.Lock()
	_, perr := h.cfg.Router.Agent().Prompt(ctx, sess.SessionID, []acp.ContentBlock{
		{Text: &acp.ContentBlockText{Text: catchup}},
	})
	sess.Mu.Unlock()
	if perr != nil {
		return fmt.Errorf("backfill prompt: %w", perr)
	}
	// Advance the checkpoint to the newest backfilled line so a crash
	// after this point doesn't replay the same history next time. The
	// live message's own checkpoint write (in run) supersedes this.
	h.checkpoint(key, newestTS)
	return nil
}

// checkpoint records the last-processed ts for a thread, logging (but
// not surfacing) a write failure — a lost checkpoint only costs a
// redundant backfill fetch on the next message, never correctness.
func (h *Handler) checkpoint(key router.ConvKey, ts string) {
	if err := h.cfg.Router.SetLastTS(key, ts); err != nil {
		kitlog.Debugf("handler: failed to record last_ts %s for %s: %v", ts, key, err)
	}
}

// formatBackfillMessage formats a Slack message for injection into the
// session during backfill. Returns "[user] text" or "" if the message
// should be skipped.
func (h *Handler) formatBackfillMessage(ctx context.Context, m slack.Message) string {
	text := strings.TrimSpace(m.Text)
	if text == "" {
		return ""
	}
	userName := h.getUserName(ctx, m.User)
	return fmt.Sprintf("[%s] %s", userName, text)
}

// getUserName looks up a user's display name via the Slack API, falling
// back to the user ID if the lookup fails. Best-effort; cached by Slack's
// client when possible.
func (h *Handler) getUserName(ctx context.Context, userID string) string {
	if userID == "" {
		return "unknown"
	}
	u, err := h.cfg.API.GetUserInfoContext(ctx, userID)
	if err != nil || u == nil {
		return userID
	}
	if u.Profile.DisplayName != "" {
		return u.Profile.DisplayName
	}
	if u.RealName != "" {
		return u.RealName
	}
	if u.Name != "" {
		return u.Name
	}
	return userID
}

// run handles a single prompt end-to-end.
func (h *Handler) run(ctx context.Context, ev slackproto.Event, key router.ConvKey, text string) error {
	// Every session call of the turn (new/resume/fork/prompt, backfill
	// included) carries the triggering message's origin _meta.
	ctx = withOrigin(ctx, ev)
	// Backfill missed thread context on a detected gap. Ambient-only:
	// backfill semantics only make sense when the bot follows a whole
	// thread. Non-fatal — a failure just means we proceed without the
	// missed context rather than dropping the live message.
	//
	// A catch-up turn already carries every missed line of the thread.
	if h.cfg.Ambient && h.cfg.Backfill && !ev.CatchUp && h.cfg.Router.Known(key) {
		if err := h.backfillIfNeeded(ctx, ev, key); err != nil {
			kitlog.Debugf("handler: backfill error: %v", err)
		}
	}

	stream := slackproto.NewPostStreamer(h.cfg.API, ev.ChannelID, ev.ThreadTS)
	stream.SetAddressee(h.addressee(ev))
	// Loop guards 1 & 2 on the outbound side: scrub the sentinel out of
	// everything we post, and remember our own ts values so Slack's
	// echo of them can be skipped on the way back in.
	stream.SetSelfDrive(h.cfg.SelfDrive)
	baseSink := newStreamingSink(stream, h.cfg.HideThinking)

	// Abstain is an ambient-only feature: an agent that follows a
	// shared thread must be able to stay silent. On the addressed/DM
	// path we never abstain (the user is talking directly to the bot),
	// so the standard eager-placeholder UX is preserved untouched.
	//
	// When abstain is active we deliberately DO NOT post the eager
	// "thinking…" placeholder or run the spinner: an abstained turn
	// must post *nothing*, and a placeholder posted up-front would
	// leak into the thread with no way to retract it cleanly. The
	// first real chunk (if any) posts the message; if the agent
	// abstains, nothing was ever posted.
	//
	// "Ambient-only" has to mean ambient-only in the CODE too: an
	// addressed turn (DM, @-mention, or self-drive) is never
	// abstain-eligible. Gating on h.cfg.Ambient alone made every
	// channel mention abstainable, and because slackproto strips the
	// <@BOT> tag out of Text the agent had no evidence it was being
	// addressed at all — so it read a direct summon as idle chatter
	// and abstained. Silent, non-deterministic, and indistinguishable
	// from the relay being down.
	addressed := ev.IsDM || ev.IsMention || ev.SelfDrive
	abstaining := h.cfg.Ambient && h.cfg.SilentSentinel != "" && !addressed

	// Login preflight: before a NEW session is created, ask the agent
	// (ACP auth/status) whether anyone is signed in. If not, offer the
	// login instead of creating a session and failing the prompt. It
	// runs before the placeholder, so the offer is the only post. Only
	// at session creation — each check is an agent round trip.
	// Skipped on an abstainable ambient turn, which must post nothing.
	if _, _, live := h.cfg.Router.Live(key); !live && !abstaining {
		if msg, need := h.convo.Broker().LoginNeeded(ctx); need {
			if err := stream.Append(ctx, toMrkdwn(msg)); err != nil {
				return err
			}
			return stream.Close(ctx, "")
		}
	}

	var sink client.SessionUpdateSink = baseSink
	var abstainSinkPtr *abstainSink
	if abstaining {
		abstainSinkPtr = newAbstainSink(baseSink, h.cfg.SilentSentinel)
		sink = abstainSinkPtr
	}

	// Watchdog: flush pending text every 1s while the prompt runs.
	wctx, wcancel := context.WithCancel(ctx)
	defer wcancel()
	go watchdog(wctx, stream)

	if !abstaining {
		// Post the "Thinking…" placeholder *immediately*, before we even
		// reach the agent — Slack has no native typing indicator, so this
		// is the user's only signal that we received the message. The
		// streamer treats the placeholder as separate from the streamed
		// buffer: the first real Append will overwrite it cleanly.
		if err := stream.Start(ctx, statusline.Thinking(statusline.Status{})); err != nil {
			kitlog.Debugf("handler: thinking placeholder post failed: %v", err)
			// Non-fatal: the streamer will fall back to posting on the
			// first real chunk.
		}
		// Spinner: animate the placeholder dots and refresh its status
		// header until the first real chunk lands. Self-disarms via
		// UpdatePlaceholder's alive=false signal once the sink's
		// FirstChunk callback fires.
		go spinner(wctx, stream, baseSink)
	}

	// The turn's bound. Armed HERE rather than at intake so it measures
	// the agent, not the relay's own setup. The sink is wrapped
	// OUTERMOST so a buffering decorator below (the abstain sink)
	// cannot make a streaming agent look silent.
	live, lctx, stopLive := h.convo.Arm(ctx)
	defer stopLive()
	sink = live.Wrap(sink)

	sess, err := h.cfg.Router.GetOrCreate(lctx, key, sink)
	if err != nil {
		_ = stream.Close(ctx, fmt.Sprintf("\n_error: %v_", err))
		return err
	}

	// Resolve the model identity — provider emoji + short display name
	// — from the thread's sticky `!model` choice, else the agent's
	// current model. Both are empty for unknown providers or when the
	// agent hasn't reported a model yet (the segment is then dropped by
	// the renderer).
	if currentID := h.convo.EffectiveModel(key.String()); currentID != "" {
		baseSink.SetModelInfo(
			statusline.ProviderEmojiForModel(currentID),
			statusline.ShortModelName(currentID),
		)
	}

	sess.Mu.Lock()
	defer sess.Mu.Unlock()
	h.cfg.Router.Touch(sess)
	// In the background: it may read Slack, and a cosmetic title must
	// not delay the turn.
	sid, root := sess.SessionID, rootText(ev)
	h.titles.Go(func() { h.syncTitle(lctx, sid, key, root) })
	// A sticky `!model` choice is pushed to the session here, lazily and
	// at most once per session, so a reset or GC'd session gets it too.
	h.convo.ApplyModel(ctx, key.String(), sess.SessionID)

	// The sender is named in the origin _meta (see withOrigin), never
	// in the prompt text.
	promptText := h.ij.Take(key.String()) + text
	if prefix := h.cfg.Router.TakePendingSystemPrompt(sess); prefix != "" {
		promptText = prefix + "\n\n" + promptText
	}

	note, fileBlocks := h.ingest(lctx, sess.Cwd, ev, live.Progress)
	blocks := append([]acp.ContentBlock{{Text: &acp.ContentBlockText{Text: strings.TrimSpace(promptText + note)}}}, fileBlocks...)
	res, err := h.cfg.Router.Agent().PromptTurn(lctx, sess.SessionID, blocks)
	stop := res.Stop
	wcancel()
	if err != nil {
		_ = stream.Close(context.Background(), h.failSuffix(lctx, err))
		// A superseded turn leaves its outbox to the turn replacing it:
		// the agent may still be writing.
		if !errors.Is(context.Cause(lctx), context.Canceled) {
			h.uploadOutbox(context.Background(), sess.Cwd, ev.ChannelID, ev.ThreadTS)
		}
		return err
	}
	// The bound covers the prompt and nothing after it. It must come
	// AFTER failSuffix, which reads the cause.
	stopLive()

	// Ambient checkpoint: record this message's ts for dedup + gap
	// detection on the next message. Addressed/DM path never touches
	// the checkpoint file.
	if h.cfg.Ambient {
		h.checkpoint(key, ev.TS)
	}

	// Abstain: if the agent's full output was the sentinel (or empty),
	// suppress the post. Because abstain mode skips the eager
	// placeholder, nothing was posted yet, so there is nothing to
	// retract — we simply return without Close (which would post the
	// buffered "thinking…" fallback body).
	if abstainSinkPtr != nil {
		abstained, ferr := abstainSinkPtr.Finalize(context.Background())
		if ferr != nil {
			kitlog.Debugf("handler: abstain finalize: %v", ferr)
		}
		if abstained {
			kitlog.Debugf("handler: agent abstained, suppressing post")
			// A file in the outbox is a reply even when the text is not.
			h.uploadOutbox(context.Background(), sess.Cwd, ev.ChannelID, ev.ThreadTS)
			h.recordTurn(key, ev.TS, "", res.LeafID)
			return nil
		}
	}

	suffix := ""
	if stop != "" && stop != acp.StopReasonEndTurn {
		suffix = fmt.Sprintf("\n_(stopped: %s)_", stop)
	}
	// Sign the answer with the status footer, as the very last thing in
	// the body. This is the ONLY place it is added, and only on the
	// success path:
	//
	//   - error turns are excluded structurally — every error return
	//     above Closes the stream with an "_error: …_" suffix and never
	//     reaches here;
	//   - an abstained turn returned earlier without Closing at all, so
	//     a suppressed post stays suppressed;
	//   - a contentless turn is filtered inside maybeAppendFooter,
	//     which returns "" when nothing was ever buffered.
	//
	// It rides in Close's suffix rather than going out as its own
	// chat.update because on this surface every update re-posts the
	// whole buffer: an unbuffered footer would be erased by the next
	// edit, and a mid-turn buffered one would be stranded above later
	// chunks. Close is idempotent, so it also cannot double-post.
	suffix += baseSink.maybeAppendFooter()
	cerr := stream.Close(context.Background(), suffix)
	// Files follow the answer they belong to.
	h.uploadOutbox(context.Background(), sess.Cwd, ev.ChannelID, ev.ThreadTS)
	h.recordTurn(key, ev.TS, stream.TS(), res.LeafID)
	return cerr
}

// recordTurn keeps a finished turn's leaf id, keyed by the Slack ts of
// its prompt and first reply message, so a later branch at a message in
// it forks there. A failed write costs only that fork point (the fork
// falls back to the session leaf), so it is logged.
func (h *Handler) recordTurn(key router.ConvKey, promptTS, replyTS, leaf string) {
	t := router.Turn{PromptTS: promptTS, ReplyTS: replyTS, Leaf: leaf}
	if err := h.cfg.Router.RecordTurn(key, t); err != nil {
		log.Printf("handler: recording turn leaf for %s: %v", key, err)
	}
}

// failSuffix names why a turn ended, for the note appended to whatever
// the agent had already streamed.
//
// The reason is read from the TURN CONTEXT's cause, not from err. An
// agent cancelled mid-prompt reports it back as an ordinary JSON-RPC
// error — "context deadline exceeded", carrying no Go sentinel — so
// classifying on err alone is how a wedged turn came to surface as a
// bare, meaningless "_error: context deadline exceeded_".
func (h *Handler) failSuffix(ctx context.Context, err error) string {
	switch cause := context.Cause(ctx); {
	case errors.Is(cause, client.ErrNoProgress):
		return fmt.Sprintf("\n_(stopped: no output and no tool activity from the agent for %s — it looks wedged)_",
			h.cfg.NoProgressTimeout)
	case errors.Is(cause, client.ErrTurnCeiling):
		return fmt.Sprintf("\n_(stopped: this turn hit the %s ceiling set by `prompt_timeout_seconds`)_",
			h.cfg.TurnCeiling)
	case errors.Is(cause, context.Canceled):
		return "\n_(superseded by your next message)_"
	}
	return fmt.Sprintf("\n_error: %v_", err)
}

func watchdog(ctx context.Context, s *slackproto.PostStreamer) {
	watchdogWithTick(ctx, s, time.Second)
}

// watchdogWithTick is the testable core: takes the tick duration as a
// parameter so tests don't need to wall-clock-poll for a 1-second
// flush.
func watchdogWithTick(ctx context.Context, s *slackproto.PostStreamer, tick time.Duration) {
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_ = s.FlushIfPending(context.Background())
		}
	}
}

// spinner animates the "Thinking…" placeholder dots and re-renders the
// live status line (model identity + mood/plan) as the agent emits
// _meta updates. Stops
// the moment the placeholder window closes (the sink's first
// user-visible write calls FirstChunk on the streamer) or ctx is
// cancelled. 1.5s is comfortably above Slack's ~1s/channel
// chat.update rate limit.
func spinner(ctx context.Context, s *slackproto.PostStreamer, sink *streamingSink) {
	spinnerWithTick(ctx, s, sink, 1500*time.Millisecond)
}

// spinnerWithTick is the testable core: takes the tick duration as a
// parameter so tests don't need to wall-clock-poll for a 1.5s frame.
func spinnerWithTick(ctx context.Context, s *slackproto.PostStreamer, sink *streamingSink, tick time.Duration) {
	t := time.NewTicker(tick)
	defer t.Stop()
	// dot frames cycle 1→2→3 chars. Starting at 0 means the first
	// rendered frame is "." (one dot), distinct from the static "…"
	// posted by Start so users see motion on the first tick.
	frames := []string{".", "..", "..."}
	i := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			frame := statusline.Spinner(sink.Status(), frames[i%len(frames)], sink.Notice())
			alive, _ := s.UpdatePlaceholder(context.Background(), frame)
			if !alive {
				return
			}
			i++
		}
	}
}
