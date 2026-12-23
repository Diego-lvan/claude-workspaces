package main

import "testing"

// TestReplyWaitsForTransferredSession: when a session moves to another agent, a late Stop of the
// process that was replaced does not answer for the new one.
func TestReplyWaitsForTransferredSession(t *testing.T) {
	p := newReplyPair(t)
	p.typed = 0
	pane := p.session(p.b).pane
	p.message()
	if _, err := p.mux.Run("set", "-p", "-t", pane, "@cw_transfer", (&agentTransfer{SessionID: "vieja"}).paneOption()); err != nil {
		t.Fatal(err)
	}
	p.hook(`{"hook_event_name":"Stop","session_id":"vieja","last_assistant_message":"del proceso anterior"}`)
	p.want("proceso reemplazado", 0, "")
	if len(replyRoutes(p.mux, pane)) != 1 || len(replyFiles(t)) != 0 {
		t.Fatal("el proceso reemplazado tomó la ruta")
	}
	p.hook(`{"hook_event_name":"Stop","session_id":"nueva","last_assistant_message":"del nuevo"}`)
	p.want("proceso nuevo", 1, "del nuevo")
}
