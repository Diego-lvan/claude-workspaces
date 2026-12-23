package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func replyFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(repliesDir(), "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// TestReplySurvivesKilledHook: Claude kills a hook after 5 seconds. Updating the notices can take
// longer on a busy machine, and the answer must be on its way by then.
func TestReplySurvivesKilledHook(t *testing.T) {
	p := newReplyPair(t)
	p.typed = 0
	if _, err := addReplyRoute(p.session(p.b), p.session(p.a)); err != nil {
		t.Fatal(err)
	}
	p.hook(`{"hook_event_name":"UserPromptSubmit","session_id":"id"}`)
	updateNotificationIndicators = func() error { runtime.Goexit(); return nil } // killed here
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.stop("terminé", "")
		t.Error("el hook debía morir a la mitad")
	}()
	<-done
	p.want("hook interrumpido", 1, "terminé")
}

// TestReplyKeptUntilTyped: an answer whose delivery died stays on disk and is retried, once at a
// time, until it reaches the sender.
func TestReplyKeptUntilTyped(t *testing.T) {
	p := newReplyPair(t)
	if _, err := addReplyRoute(p.session(p.b), p.session(p.a)); err != nil {
		t.Fatal(err)
	}
	age := func(d time.Duration) {
		t.Helper()
		for _, f := range replyFiles(t) {
			if err := os.Chtimes(f, time.Now().Add(-d), time.Now().Add(-d)); err != nil {
				t.Fatal(err)
			}
		}
	}
	started := 0
	startDelivery = func(string) { started++ } // the process dies before doing anything
	p.stop("no me pierdas", "")
	if files := replyFiles(t); len(files) != 1 || len(replyRoutes(p.mux, p.session(p.b).pane)) != 1 {
		t.Fatal("el turno debe quedar guardado y la ruta intacta", files)
	}
	retryReplies()
	if started != 1 {
		t.Fatal("reintentó una entrega que apenas empieza", started)
	}
	// The retry routes the turn; the delivery of the answer dies too.
	age(time.Minute)
	startDelivery = func(file string) {
		startDelivery = func(string) { started++ }
		p.deliver(file)
	}
	retryReplies()
	files := replyFiles(t)
	if len(files) != 1 || len(replyRoutes(p.mux, p.session(p.b).pane)) != 0 {
		t.Fatal("la respuesta debe quedar guardada antes de borrar la ruta", files)
	}
	// While a delivery holds the file, nobody else types it.
	age(time.Minute)
	started = 0
	lock := lockReplyFile(files[0])
	retryReplies()
	lock.Close()
	if started != 0 {
		t.Fatal("dos entregas de la misma respuesta")
	}
	startDelivery = p.deliver
	retryReplies()
	p.want("reintento", 1, "no me pierdas")
	waitScreen(t, p.session(p.a), "no me pierdas")
	if files := replyFiles(t); len(files) != 0 {
		t.Fatal("quedó una respuesta ya entregada", files)
	}
	// Nobody could take it in a day.
	if _, err := writeReplyFile(replyFilePrefix, pendingReply{Text: "vieja"}); err != nil {
		t.Fatal(err)
	}
	age(replyMaxAge + time.Hour)
	retryReplies()
	if len(replyFiles(t)) != 0 || len(p.delivered) != 1 {
		t.Fatal("respuesta caducada")
	}
}

// TestDeliverWaitsForMissingSession: a sender that is missing for a moment is not a closed one.
func TestDeliverWaitsForMissingSession(t *testing.T) {
	p := newReplyPair(t)
	old := deliveryRetry
	deliveryRetry = 300 * time.Millisecond
	t.Cleanup(func() { deliveryRetry = old })
	late := Slot{ID: newUUID(), Kind: kindClaude, Alias: "tarde", Cwd: p.a.Cwd}
	created := make(chan error, 1)
	go func() {
		time.Sleep(500 * time.Millisecond)
		_, err := p.mux.createWindow(windowSpec{session: "t01", slot: late, name: "tarde", argv: fakeAgent})
		created <- err
	}()
	left := deliverTo([]string{p.mux.WS + "/" + late.ID}, "ya volviste", 30*time.Second)
	if err := <-created; err != nil || len(left) != 0 {
		t.Fatal(err, left)
	}
	waitScreen(t, p.session(late), "ya volviste")
	// A closed one is given up on, and a workspace that is not running is not a closed session.
	if left := deliverTo([]string{p.mux.WS + "/" + newUUID()}, "nadie", 30*time.Second); len(left) != 0 {
		t.Fatal("esperó a una sesión cerrada", left)
	}
	if left := deliverTo([]string{"apagado-" + shortID() + "/" + late.ID}, "luego", time.Second); len(left) != 1 {
		t.Fatal("descartó la respuesta de un workspace apagado")
	}
}

// TestFailedSendKeepsEarlierRoute: a message that cannot be sent does not cancel the answer that an
// earlier one is waiting for, and leaves nothing behind when there was none.
func TestFailedSendKeepsEarlierRoute(t *testing.T) {
	p := newReplyPair(t)
	p.typed = 0
	pane := p.session(p.b).pane
	const ask = `{"hook_event_name":"PermissionRequest","session_id":"id"}`
	p.hook(ask) // it waits for the user: cw send fails
	if err := p.send("beta"); err == nil {
		t.Fatal("envió a una sesión que espera una respuesta")
	}
	if r := replyRoutes(p.mux, pane); len(r) != 0 {
		t.Fatal("quedó la ruta de un mensaje no enviado", r)
	}
	if _, err := addReplyRoute(p.session(p.b), p.session(p.a)); err != nil {
		t.Fatal(err)
	}
	p.stop("parcial", `{"type":"shell","status":"running"}`)
	p.want("respuesta parcial", 1, "parcial")
	p.hook(ask)
	if err := p.send("beta"); err == nil {
		t.Fatal("envió a una sesión que espera una respuesta")
	}
	p.stop("avance", `{"type":"shell","status":"running"}`)
	p.want("el envío fallido no pide otra respuesta", 1, "parcial")
	p.stop("final", "")
	p.want("respuesta al primer mensaje", 2, "final")
}
