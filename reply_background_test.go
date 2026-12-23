package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestReplyWithBackgroundTasks: a session that ends its turn with a process still running answers
// whoever wrote to it, once per message; the turns in between stay quiet and the last one arrives.
func TestReplyWithBackgroundTasks(t *testing.T) {
	isolateUsage(t)
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux no disponible")
	}
	oldIndicators, oldBadge, oldPlayer, oldDelivery, oldStdin := updateNotificationIndicators, requestNativeBadge, playNotification, startDelivery, os.Stdin
	defer func() {
		updateNotificationIndicators, requestNativeBadge, playNotification, startDelivery, os.Stdin = oldIndicators, oldBadge, oldPlayer, oldDelivery, oldStdin
	}()
	updateNotificationIndicators = func() error { return nil }
	requestNativeBadge = func() error { return nil }
	sounds := 0
	playNotification = func(string, int) error { sounds++; return nil }
	var delivered []pendingReply
	startDelivery = func(file string) {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var p pendingReply
		if err := json.Unmarshal(data, &p); err != nil {
			t.Fatal(err)
		}
		delivered = append(delivered, p)
		if len(delivered) > 1 {
			return // the fake agent does not redraw its box, so only the first one is typed for real
		}
		if err := cmdDeliver([]string{file}); err != nil {
			t.Fatal(err)
		}
	}

	mux := Tmux{WS: "reply-" + shortID()}
	t.Cleanup(func() { _, _ = mux.Run("kill-server") })
	root := t.TempDir()
	a := Slot{ID: newUUID(), Kind: kindClaude, Alias: "alfa", Cwd: root}
	b := Slot{ID: newUUID(), Kind: kindClaude, Alias: "beta", Cwd: root}
	if _, err := mux.createWindow(windowSpec{session: "t01", first: true, slot: a, name: "alfa", argv: fakeAgent}); err != nil {
		t.Fatal(err)
	}
	if _, err := mux.createWindow(windowSpec{session: "t01", slot: b, name: "beta", argv: fakeAgent}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CW_WS", mux.WS)
	t.Setenv("TMUX_PANE", "")
	session := func(id string) *mcpSession {
		t.Helper()
		s, err := findSession(map[string]any{"sesion": id, "workspace": mux.WS})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	send := func(args ...string) {
		t.Helper()
		t.Setenv("CW_SLOT", a.ID)
		if err := cmdSend(append(args, "--", "sigue")); err != nil {
			t.Fatal(err)
		}
	}
	hook := func(input string) {
		t.Helper()
		t.Setenv("CW_SLOT", b.ID)
		f, err := os.CreateTemp(t.TempDir(), "hook")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		_, _ = f.WriteString(input)
		_, _ = f.Seek(0, 0)
		os.Stdin = f
		if err := cmdHook(); err != nil {
			t.Fatal(err)
		}
	}
	prompt := func() { t.Helper(); hook(`{"hook_event_name":"UserPromptSubmit","session_id":"id"}`) }
	stop := func(text, tasks string) {
		t.Helper()
		hook(`{"hook_event_name":"Stop","session_id":"id","last_assistant_message":"` + text + `","background_tasks":[` + tasks + `]}`)
	}
	want := func(step string, n int, text string) {
		t.Helper()
		if len(delivered) != n || (n > 0 && delivered[n-1].Text != text) {
			t.Fatalf("%s: entregas %+v", step, delivered)
		}
	}
	const shell = `{"id":"a","type":"shell","status":"running","command":"sleep 60"}`

	// The case reported: a message, a note without reply and another message while it works, and a
	// turn that ends asking for something with two shells still running.
	send("beta")
	prompt()
	send("--sin-respuesta", "beta")
	send("beta")
	stop("sigo con el paso dos", shell+","+shell)
	want("cierre con procesos", 1, "sigo con el paso dos")
	waitScreen(t, session(a.ID), "sigo con el paso dos")
	waitScreen(t, session(a.ID), "2 procesos en segundo plano")
	if got := session(b.ID).Status; got != "en segundo plano" {
		t.Fatal("estado", got)
	}
	if sounds != 0 {
		t.Fatal("aviso de fin con procesos en curso")
	}

	// It wakes up when a process reports back: working again, and no news to the coordinator.
	hook(`{"hook_event_name":"PostToolUse","session_id":"id"}`)
	if got := session(b.ID).Status; got != "trabajando" {
		t.Fatal("estado al despertar", got)
	}
	stop("avance 1", shell)
	stop("avance 2", shell)
	want("avances intermedios", 1, "sigo con el paso dos")

	// A new message is owed its own answer, also with the process still running.
	if err := addReplyRoute(session(b.ID), session(a.ID)); err != nil { // what cw send does first
		t.Fatal(err)
	}
	prompt()
	stop("segunda respuesta", shell)
	want("segundo mensaje", 2, "segunda respuesta")

	// Nothing left running: the final answer arrives and the route is gone.
	stop("resultado final", "")
	want("cierre final", 3, "resultado final")
	if strings.Contains(session(b.ID).Status, "plano") || sounds != 1 {
		t.Fatal("cierre final", session(b.ID).Status, sounds)
	}
	stop("otra cosa", "")
	want("sin ruta", 3, "resultado final")
	for _, o := range []string{replyRouteOption, replyPartialOption} {
		if r := paneRoutes(mux, session(b.ID).pane, o); len(r) != 0 {
			t.Fatal("rutas sin limpiar", o, r)
		}
	}
}
