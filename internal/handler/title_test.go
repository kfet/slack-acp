package handler

import (
	"context"
	"errors"
	"strings"
	"testing"

	acp "github.com/coder/acp-go-sdk"

	"github.com/kfet/slack-acp/internal/router"
	"github.com/kfet/slack-acp/internal/slackproto"
	"github.com/slack-go/slack"
)

func TestSessionTitle(t *testing.T) {
	long := strings.Repeat("x", 200)
	for _, tc := range []struct{ ch, root, want string }{
		{"general", "fix the build\nmore", "#general: fix the build"},
		{"", "  just   root ", "just root"},
		{"general", "", "#general"},
		{"", "", ""},
	} {
		if got := sessionTitle(tc.ch, tc.root); got != tc.want {
			t.Errorf("sessionTitle(%q,%q) = %q, want %q", tc.ch, tc.root, got, tc.want)
		}
	}
	if got := []rune(sessionTitle("general", long)); len(got) > maxSessionTitle || got[len(got)-1] != '…' {
		t.Errorf("long title not truncated: %q", string(got))
	}
}

func titleEnv(t *testing.T) *branchEnv {
	t.Helper()
	e := newBranchEnv(t, Config{})
	e.fa.caps.SessionTitle = true
	return e
}

func TestTitleOnFirstTurnAndBranch(t *testing.T) {
	e := titleEnv(t)
	e.send(t, slackproto.Event{UserID: "U1", ChannelID: "C1", ThreadTS: "1.0", TS: "1.0", Text: "hello <@U9> there"})
	if got := e.fa.titleOf("sid"); got != "#general: hello there" {
		t.Fatalf("title = %q", got)
	}
	e.send(t, slackproto.Event{UserID: "U1", ChannelID: "C1", ThreadTS: "1.0", TS: "1.3", Text: "!branch dig deeper"})
	if got := e.fa.titleOf("fork-1"); got != "#general: dig deeper" {
		t.Fatalf("branch title = %q", got)
	}
}

func TestTitleReadsRootForReply(t *testing.T) {
	e := titleEnv(t)
	e.bs.replies = []slack.Message{msg("1.0", "1.0", "U1", "", "the root")}
	e.send(t, slackproto.Event{UserID: "U1", ChannelID: "D1", ThreadTS: "1.0", TS: "1.5", Text: "a reply"})
	if got := e.fa.titleOf("sid"); got != "the root" {
		t.Fatalf("title = %q", got)
	}
}

func TestTitleSkippedWithoutCapability(t *testing.T) {
	e := newBranchEnv(t, Config{})
	e.send(t, slackproto.Event{UserID: "U1", ChannelID: "C1", ThreadTS: "1.0", TS: "1.0", Text: "hello"})
	if e.fa.titles != nil {
		t.Fatalf("titled without capability: %v", e.fa.titles)
	}
}

func TestTitleFailuresDoNotFailTurn(t *testing.T) {
	e := titleEnv(t)
	e.bs.repErr = true
	e.fa.titleErr = errors.New("boom")
	// Channel lookup fails, root read fails, SetTitle fails: the turn
	// still runs.
	e.send(t, slackproto.Event{UserID: "U1", ChannelID: "CERR", ThreadTS: "1.0", TS: "1.5", Text: "hi"})
	if len(e.promptsOf("sid")) != 1 {
		t.Fatal("turn did not run")
	}
	// Nothing to title at all: no SetTitle call.
	e.fa.titleErr = nil
	e.h.syncTitle(context.Background(), "s2", router.ConvKey{ChannelID: "CERR", ThreadTS: "1.0"}, "")
	if e.fa.titles != nil {
		t.Fatalf("titled with empty title: %v", e.fa.titles)
	}
	// SetTitle failure is logged, and retried on a later call; success
	// is cached.
	key := router.ConvKey{ChannelID: "C1", ThreadTS: "1.0"}
	e.fa.titleErr = errors.New("boom")
	e.h.syncTitle(context.Background(), "sid", key, "x")
	if _, ok := e.h.titled.Load(key.String()); ok {
		t.Fatal("a failed SetTitle marked the session titled")
	}
	e.fa.titleErr = nil
	e.h.syncTitle(context.Background(), "sid", key, "x")
	if got := e.fa.titleOf("sid"); got != "#general: x" {
		t.Fatalf("title = %q", got)
	}
	e.h.syncTitle(context.Background(), "sid", key, "y")
	if got := e.fa.titleOf("sid"); got != "#general: x" {
		t.Fatalf("retitled a titled session: %q", got)
	}
	// An agent already holding the title is not called again.
	e.fa.titles["s3"] = "#general: z"
	e.fa.titleErr = errors.New("must not be called")
	e.h.syncTitle(context.Background(), "s3", key, "z")
	if v, ok := e.h.titled.Load(key.String()); v != acp.SessionId("s3") || !ok {
		t.Fatal("a session already holding its title is not marked titled")
	}
	// A new session in the same thread (reset, GC) is titled again.
	e.fa.titleErr = nil
	e.h.syncTitle(context.Background(), "s4", key, "w")
	if got := e.fa.titleOf("s4"); got != "#general: w" {
		t.Fatalf("new session title = %q", got)
	}
	// No session id: nothing to do.
	e.h.syncTitle(context.Background(), "", key, "z")
}
