package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	p.message()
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
	p.message()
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
	p.message()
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

// TestMessageArrivesAsTurnEnds: the turn that is ending did not see the message, so its sender keeps
// waiting for the next one.
func TestMessageArrivesAsTurnEnds(t *testing.T) {
	p := newReplyPair(t)
	p.typed = 0
	pane := p.session(p.b).pane
	waiting := func(step string, n int) {
		t.Helper()
		if r := replyRoutes(p.mux, pane); len(r) != n {
			t.Fatal(step, r)
		}
	}
	// cw send is still typing it.
	p.message()
	if _, err := addReplyRoute(p.session(p.b), p.session(p.a)); err != nil {
		t.Fatal(err)
	}
	p.stop("respuesta 1", "")
	p.want("mensaje a medio escribir", 1, "respuesta 1")
	waiting("se perdió la ruta del mensaje a medio escribir", 1)
	markSent(p.session(p.b), p.session(p.a))
	time.Sleep(2 * time.Millisecond)
	p.stop("respuesta 2", "")
	p.want("turno que lo atiende", 2, "respuesta 2")
	waiting("la ruta debe borrarse", 0)

	// It is in, but queued: the transcript says so.
	transcript := filepath.Join(t.TempDir(), "t.jsonl")
	queue := func(op, text string) {
		t.Helper()
		f, err := os.OpenFile(transcript, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		fmt.Fprintf(f, `{"type":"queue-operation","operation":%q,"content":%q,"timestamp":%q}`+"\n", op, text, time.Now().UTC().Format(time.RFC3339Nano))
	}
	stop := func(text, tasks string) {
		t.Helper()
		p.hook(`{"hook_event_name":"Stop","session_id":"id","transcript_path":"` + transcript + `","last_assistant_message":"` + text + `","background_tasks":[` + tasks + `]}`)
	}
	p.message()
	queue("enqueue", "sigue")
	p.message()
	stop("respuesta 3", "")
	p.want("mensaje en cola", 3, "respuesta 3")
	waiting("se perdió la ruta del mensaje en cola", 1)
	queue("dequeue", "")
	stop("respuesta 4", "")
	p.want("turno que atiende la cola", 4, "respuesta 4")
	waiting("la ruta debe borrarse", 0)

	// The same with a process running: the partial answer of the first does not count for the second.
	const shell = `{"type":"shell","status":"running"}`
	p.message()
	queue("enqueue", "otra")
	p.message()
	stop("respuesta 5", shell)
	queue("dequeue", "")
	stop("respuesta 6", shell)
	p.want("cola con procesos", 6, "respuesta 6")
	stop("avance", shell)
	p.want("avance", 6, "respuesta 6")
}

func TestQueuedSince(t *testing.T) {
	base := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	const stop = "stop"
	for name, c := range map[string]struct {
		lines []string // operation:text, one per minute
		want  int      // the minute of the first message still queued, or -1
	}{
		"vacía":                     {nil, -1},
		"atendido":                  {[]string{"enqueue:a", "dequeue:"}, -1},
		"en cola":                   {[]string{"enqueue:a"}, 0},
		"recogido a media tarea":    {[]string{"enqueue:a", "enqueue:b", "remove:b"}, 0},
		"aviso de un proceso":       {[]string{"enqueue:<task-notification>x", "enqueue:a"}, 1},
		"solo avisos":               {[]string{"enqueue:<task-notification>x"}, -1},
		"cola vaciada":              {[]string{"enqueue:a", "enqueue:b", "popAll:"}, -1},
		"de una sesión ya cerrada":  {[]string{"enqueue:a", stop, stop, stop, stop, "enqueue:b"}, 5},
		"llegado después del turno": {[]string{"", "", "", "", "", "", "", "", "", "", "", "enqueue:a"}, -1},
	} {
		var b strings.Builder
		for i, l := range c.lines {
			at := base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339Nano)
			if op, text, ok := strings.Cut(l, ":"); ok {
				fmt.Fprintf(&b, `{"type":"queue-operation","operation":%q,"content":%q,"timestamp":%q}`+"\n", op, text, at)
			} else if l == stop {
				fmt.Fprintf(&b, `{"type":"system","subtype":"stop_hook_summary","timestamp":%q}`+"\n", at)
			}
		}
		path := filepath.Join(t.TempDir(), "t.jsonl")
		if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		want := time.Time{}
		if c.want >= 0 {
			want = base.Add(time.Duration(c.want) * time.Minute)
		}
		if got := queuedSince(path, base.Add(10*time.Minute)); !got.Equal(want) {
			t.Errorf("%s: %v, quería %v", name, got, want)
		}
	}
}
