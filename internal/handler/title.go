package handler

import (
	"context"
	"log"
	"regexp"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kfet/slack-acp/internal/router"
	"github.com/kfet/slack-acp/internal/slackproto"
	"github.com/slack-go/slack"
)

// mentionRe matches a Slack user mention, <@U123> or <@U123|name>.
var mentionRe = regexp.MustCompile(`<@[^>]*>`)

// titleTimeout bounds one session/set_title call. A title is cosmetic:
// a slow agent must not hold up a turn for it.
const titleTimeout = 10 * time.Second

// maxSessionTitle bounds the title the relay gives a session.
const maxSessionTitle = 80

// sessionTitle is the ACP session title for a Slack thread: the
// channel name and the thread root's first line, truncated. Either part
// may be empty; both empty yields "".
func sessionTitle(channel, root string) string {
	root = deriveTitle(root)
	switch {
	case channel == "":
		return truncateRunes(root, maxSessionTitle)
	case root == "":
		return truncateRunes("#"+channel, maxSessionTitle)
	}
	return truncateRunes("#"+channel+": "+root, maxSessionTitle)
}

// syncTitle gives agent session sid a title naming key's Slack thread
// (ACP session/set_title), so the agent's own session list names the
// conversation the way the humans see it. root is the thread root's
// text when the caller already has it; otherwise it is read from Slack.
//
// It does nothing when the agent does not advertise
// sessionCapabilities.title, or once a title was set for sid in this
// process (tracked per thread, so the map is bounded by threads). A failure is logged and never returned: a title must not
// fail a turn or a branch.
func (h *Handler) syncTitle(ctx context.Context, sid acp.SessionId, key router.ConvKey, root string) {
	agent := h.cfg.Router.Agent()
	if sid == "" || !agent.Caps().SessionTitle {
		return
	}
	if v, ok := h.titled.Load(key.String()); ok && v == sid {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), titleTimeout)
	defer cancel()
	if strings.TrimSpace(root) == "" {
		if m, err := h.findMessage(ctx, key.ChannelID, key.ThreadTS); err == nil {
			root = m.Text
		} else {
			log.Printf("handler: title for %s: reading the thread root: %v", key, err)
		}
	}
	title := sessionTitle(h.channelName(ctx, key.ChannelID), slackTextForTitle(root))
	if title == "" {
		return
	}
	if t, ok := agent.SessionTitle(sid); ok && t == title {
		h.titled.Store(key.String(), sid)
		return
	}
	if _, err := agent.SetTitle(ctx, sid, title); err != nil {
		log.Printf("handler: setting the title of session %s to %q failed: %v", sid, title, err)
		return
	}
	h.titled.Store(key.String(), sid)
}

// slackTextForTitle drops user mentions from Slack text so the title
// does not carry raw <@U…> tokens.
func slackTextForTitle(s string) string {
	return strings.TrimSpace(mentionRe.ReplaceAllString(s, ""))
}

// channelName is the Slack channel's name, cached; "" when Slack will
// not say (a DM, a missing scope, an API error). A failed lookup is
// cached too, so a channel the bot cannot read costs one call.
func (h *Handler) channelName(ctx context.Context, id string) string {
	if v, ok := h.chanNames.Load(id); ok {
		return v.(string)
	}
	ch, err := h.cfg.API.GetConversationInfoContext(ctx, &slack.GetConversationInfoInput{ChannelID: id})
	if err != nil {
		log.Printf("handler: title: reading channel %s: %v", id, err)
	}
	name := ""
	if err == nil && !ch.IsIM {
		name = ch.Name
	}
	h.chanNames.Store(id, name)
	return name
}

// rootText is ev's text when ev is its thread's root message, else "".
func rootText(ev slackproto.Event) string {
	if ev.TS != "" && ev.TS == ev.ThreadTS {
		return ev.Text
	}
	return ""
}
