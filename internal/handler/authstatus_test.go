package handler

import (
	"strings"
	"testing"

	"github.com/kfet/acp-kit/client"

	"github.com/kfet/slack-acp/internal/router"
	"github.com/kfet/slack-acp/internal/slackproto"
)

func TestLoginPreflightOffersLoginInsteadOfSession(t *testing.T) {
	e := newBranchEnv(t, Config{})
	e.fa.auth = &client.AuthStatus{State: client.AuthUnauthenticated}
	e.send(t, slackproto.Event{UserID: "U1", ChannelID: "C1", ThreadTS: "1.0", TS: "1.0", Text: "hi"})
	if got := e.promptsOf("sid"); len(got) != 0 {
		t.Fatalf("prompted while signed out: %v", got)
	}
	if _, _, live := e.r.Live(e.h.keyOf(slackproto.Event{ChannelID: "C1", ThreadTS: "1.0"})); live {
		t.Fatal("session created while signed out")
	}
	p := e.bs.inThread("1.0")
	if len(p) == 0 || !strings.Contains(p[len(p)-1].text, "!login oauth") {
		t.Fatalf("no login offer: %+v", p)
	}

	// Signed in: the session is created and prompted. Afterwards the
	// preflight is skipped, so a later sign-out does not block the live
	// session (it runs only at session creation).
	e.fa.mu.Lock()
	e.fa.auth.State = client.AuthAuthenticated
	e.fa.mu.Unlock()
	e.send(t, slackproto.Event{UserID: "U1", ChannelID: "C1", ThreadTS: "1.0", TS: "1.1", Text: "again"})
	e.fa.mu.Lock()
	e.fa.auth.State = client.AuthUnauthenticated
	e.fa.mu.Unlock()
	e.send(t, slackproto.Event{UserID: "U1", ChannelID: "C1", ThreadTS: "1.0", TS: "1.2", Text: "more"})
	if got := e.promptsOf("sid"); len(got) != 2 {
		t.Fatalf("prompts = %v", got)
	}
}

func TestLoginPreflightPostFailure(t *testing.T) {
	e := newBranchEnv(t, Config{})
	e.fa.auth = &client.AuthStatus{State: client.AuthUnauthenticated}
	e.bs.failReply = true
	e.send(t, slackproto.Event{UserID: "U1", ChannelID: "C1", ThreadTS: "1.0", TS: "1.0", Text: "hi"})
	if got := e.promptsOf("sid"); len(got) != 0 {
		t.Fatalf("prompted while signed out: %v", got)
	}
}

func TestStatusShowsSignedIn(t *testing.T) {
	e := newBranchEnv(t, Config{})
	e.fa.auth = &client.AuthStatus{State: client.AuthAuthenticated, Accounts: []client.AuthAccount{{Label: "Anthropic", Active: true}}}
	e.send(t, slackproto.Event{UserID: "U1", ChannelID: "C1", ThreadTS: "1.0", TS: "1.0", Text: "!status"})
	p := e.bs.inThread("1.0")
	if len(p) == 0 || !strings.Contains(p[len(p)-1].text, "signed in: Anthropic") {
		t.Fatalf("!status = %+v", p)
	}
}

func TestPostToThread(t *testing.T) {
	e := newBranchEnv(t, Config{})
	if err := e.h.PostTo("C1/1.0/U2#U2", "Signed in to **OAuth**."); err != nil {
		t.Fatal(err)
	}
	p := e.bs.inThread("1.0")
	if len(p) != 1 || p[0].channel != "C1" || !strings.Contains(p[0].text, "<@U2>") || !strings.Contains(p[0].text, "*OAuth*") || strings.Contains(p[0].text, "**") {
		t.Fatalf("posts = %+v", p)
	}
	e.send(t, slackproto.Event{UserID: "U2", ChannelID: "D1", ThreadTS: "3.0", TS: "3.0", Text: "!help", IsDM: true})
	if err := e.h.PostTo("D1/2.0/U2", "x"); err != nil {
		t.Fatal(err)
	}
	if p := e.bs.inThread("2.0"); len(p) != 1 || strings.Contains(p[0].text, "<@") {
		t.Fatalf("DM post = %+v", p)
	}
	e.bs.failReply = true
	if err := e.h.PostTo("C1/1.0", "x"); err == nil {
		t.Fatal("want post error")
	}
}

func TestLoginPreflightSkippedWhenAbstaining(t *testing.T) {
	e := newBranchEnv(t, Config{Ambient: true, SilentSentinel: "<<SILENT>>"})
	e.fa.auth = &client.AuthStatus{State: client.AuthAuthenticated}
	e.send(t, slackproto.Event{UserID: "U1", BotUserID: "BBOT", ChannelID: "C1", ThreadTS: "1.0", TS: "1.0", Text: "<@BBOT> hi", IsMention: true})
	e.r.Reset(router.ConvKey{ChannelID: "C1", ThreadTS: "1.0"})
	e.fa.mu.Lock()
	e.fa.auth.State = client.AuthUnauthenticated
	e.fa.mu.Unlock()
	e.send(t, slackproto.Event{UserID: "U2", BotUserID: "BBOT", ChannelID: "C1", ThreadTS: "1.0", TS: "2.0", Text: "chatter"})
	for _, p := range e.bs.inThread("1.0") {
		if strings.Contains(p.text, "!login") {
			t.Fatalf("login offer posted on an ambient turn: %+v", p)
		}
	}
	if got := e.promptsOf("sid"); len(got) != 2 {
		t.Fatalf("ambient turn not prompted: %v", got)
	}
}
