package main

import (
	"strings"
	"testing"
)

// TestReplyWithBackgroundTasks: a session that ends its turn with a process still running answers
// whoever wrote to it, once per message; the turns in between stay quiet and the last one arrives.
func TestReplyWithBackgroundTasks(t *testing.T) {
	p := newReplyPair(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const prompt = `{"hook_event_name":"UserPromptSubmit","session_id":"id"}`
	const shell = `{"id":"a","type":"shell","status":"running","command":"sleep 60"}`

	// The case reported: a message, a note without reply and another message while it works, and a
	// turn that ends asking for something with two shells still running.
	must(p.send("beta"))
	p.hook(prompt)
	must(p.send("--sin-respuesta", "beta"))
	must(p.send("beta"))
	p.stop("sigo con el paso dos", shell+","+shell)
	p.want("cierre con procesos", 1, "sigo con el paso dos")
	waitScreen(t, p.session(p.a), "sigo con el paso dos")
	waitScreen(t, p.session(p.a), "2 procesos en segundo plano")
	if got := p.session(p.b).Status; got != "en segundo plano" {
		t.Fatal("estado", got)
	}
	if p.sounds != 0 {
		t.Fatal("aviso de fin con procesos en curso")
	}

	// It wakes up when a process reports back: working again, and no news to the coordinator.
	p.hook(`{"hook_event_name":"PostToolUse","session_id":"id"}`)
	if got := p.session(p.b).Status; got != "trabajando" {
		t.Fatal("estado al despertar", got)
	}
	p.stop("avance 1", shell)
	p.stop("avance 2", shell)
	p.want("avances intermedios", 1, "sigo con el paso dos")

	// A new message is owed its own answer, also with the process still running.
	if _, err := addReplyRoute(p.session(p.b), p.session(p.a)); err != nil { // what cw send does first
		t.Fatal(err)
	}
	p.hook(prompt)
	p.stop("segunda respuesta", shell)
	p.want("segundo mensaje", 2, "segunda respuesta")

	// Nothing left running: the final answer arrives and the route is gone.
	p.stop("resultado final", "")
	p.want("cierre final", 3, "resultado final")
	if strings.Contains(p.session(p.b).Status, "plano") || p.sounds != 1 {
		t.Fatal("cierre final", p.session(p.b).Status, p.sounds)
	}
	p.stop("otra cosa", "")
	p.want("sin ruta", 3, "resultado final")
	for _, o := range []string{replyRouteOption, replyPartialOption} {
		if r := paneRoutes(p.mux, p.session(p.b).pane, o); len(r) != 0 {
			t.Fatal("rutas sin limpiar", o, r)
		}
	}
}
