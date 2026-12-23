package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// replyPair is two sessions with fake agents: alfa writes to beta, and beta's hooks run here.
type replyPair struct {
	t         *testing.T
	mux       Tmux
	a, b      Slot
	delivered []pendingReply // what cw _deliver was asked to type
	typed     int            // how many of them to type for real: the fake agent does not redraw its box
	sounds    int
}

func newReplyPair(t *testing.T) *replyPair {
	t.Helper()
	isolateUsage(t)
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux no disponible")
	}
	oldIndicators, oldBadge, oldPlayer, oldDelivery, oldStdin, oldPanel := updateNotificationIndicators, requestNativeBadge, playNotification, startDelivery, os.Stdin, panelArgv
	t.Cleanup(func() {
		updateNotificationIndicators, requestNativeBadge, playNotification, startDelivery, os.Stdin, panelArgv = oldIndicators, oldBadge, oldPlayer, oldDelivery, oldStdin, oldPanel
	})
	p := &replyPair{t: t, mux: Tmux{WS: "reply-" + shortID()}, typed: 1}
	updateNotificationIndicators = func() error { return nil }
	requestNativeBadge = func() error { return nil }
	playNotification = func(string, int) error { p.sounds++; return nil }
	panelArgv = func(string, string) []string { return []string{"sleep", "300"} }
	startDelivery = p.deliver
	t.Cleanup(func() { _, _ = p.mux.Run("kill-server") })
	p.a = Slot{ID: newUUID(), Kind: kindClaude, Alias: "alfa", Cwd: t.TempDir()}
	p.b = Slot{ID: newUUID(), Kind: kindClaude, Alias: "beta", Cwd: p.a.Cwd}
	for i, s := range []Slot{p.a, p.b} {
		if _, err := p.mux.createWindow(windowSpec{session: "t01", first: i == 0, slot: s, name: s.Alias, argv: fakeAgent}); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CW_WS", p.mux.WS)
	t.Setenv("TMUX_PANE", "")
	return p
}

// deliver stands for the detached cw _deliver.
func (p *replyPair) deliver(file string) {
	if strings.HasPrefix(filepath.Base(file), replyFilePrefix) {
		data, err := os.ReadFile(file)
		if err != nil {
			p.t.Error(err)
			return
		}
		var r pendingReply
		if err := json.Unmarshal(data, &r); err != nil {
			p.t.Error(err)
		}
		p.delivered = append(p.delivered, r)
		if len(p.delivered) > p.typed {
			return
		}
	}
	if err := cmdDeliver([]string{file}); err != nil {
		p.t.Error(err)
	}
}

func (p *replyPair) session(s Slot) *mcpSession {
	p.t.Helper()
	found, err := findSession(map[string]any{"sesion": s.ID, "workspace": p.mux.WS})
	if err != nil {
		p.t.Fatal(err)
	}
	return found
}

func (p *replyPair) send(args ...string) error {
	p.t.Setenv("CW_SLOT", p.a.ID)
	return cmdSend(append(args, "--", "sigue"))
}

// message stands for a cw send that worked, without typing it.
func (p *replyPair) message() {
	p.t.Helper()
	if _, err := addReplyRoute(p.session(p.b), p.session(p.a)); err != nil {
		p.t.Fatal(err)
	}
	markSent(p.session(p.b), p.session(p.a))
	time.Sleep(2 * time.Millisecond)
}

// hook runs one of beta's hooks.
func (p *replyPair) hook(input string) {
	p.t.Helper()
	p.t.Setenv("CW_SLOT", p.b.ID)
	file := filepath.Join(p.t.TempDir(), "hook")
	if err := os.WriteFile(file, []byte(input), 0o600); err != nil {
		p.t.Fatal(err)
	}
	f, err := os.Open(file)
	if err != nil {
		p.t.Fatal(err)
	}
	defer f.Close()
	os.Stdin = f
	if err := cmdHook(); err != nil {
		p.t.Fatal(err)
	}
}

func (p *replyPair) stop(text, tasks string) {
	p.t.Helper()
	p.hook(`{"hook_event_name":"Stop","session_id":"id","last_assistant_message":"` + text + `","background_tasks":[` + tasks + `]}`)
}

func (p *replyPair) want(step string, n int, text string) {
	p.t.Helper()
	if len(p.delivered) != n || (n > 0 && p.delivered[n-1].Text != text) {
		p.t.Fatalf("%s: entregas %+v", step, p.delivered)
	}
}
