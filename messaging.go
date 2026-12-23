package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Session-to-session tools, without MCP and without Claude's own messaging: every Claude session
// cw starts learns (through its system prompt) to run these commands with Bash.
//
//	cw yo                         who am I: workspace, tab, view and session id
//	cw tool [nombre] [--arg v…]   the same tools as cw mcp, from the command line
//	cw send <sesión> -- <texto>   types a message into another session; when that session ends
//	                              its turn, its final answer is typed back into the sender
//
// The reply route lives on the target's pane (@cw_reply_to): one "workspace/slot" per sender.
// The Stop hook of the target only writes the turn down and starts a detached process, because the
// hook has a 5-second budget and the sender may be busy or asking. That process saves the answer for
// each sender, clears the route and types the answer; the answer is forgotten once it was typed.
//
// A turn that ends with background work still running answers each sender once per message, marked
// as partial, and keeps the route: it may be asking for something, and that work may never end (a
// dev server). The turns that follow only report progress, so they wait for the one that ends with
// nothing running. @cw_reply_partial holds the senders that already got their partial answer.
//
// A message can arrive while a turn is ending: that turn never saw it, and the next one answers it.
// @cw_reply_sent holds when each sender's last message was in ("workspace/slot@milliseconds"), so a
// turn only clears the routes of messages it can have seen. In doubt the route stays: an answer too
// many is better than one lost.

const (
	replySentOption    = "@cw_reply_sent"
	replyRouteOption   = "@cw_reply_to"
	replyPartialOption = "@cw_reply_partial"
)

// callerWorkspace fills the workspace from the calling session when it runs inside cw.
func callerWorkspace(a map[string]any) {
	if argStr(a, "workspace") == "" && os.Getenv("CW_WS") != "" {
		a["workspace"] = os.Getenv("CW_WS")
	}
}

// caller is the session running this command, when it runs inside a cw session.
func caller() (*mcpSession, error) {
	ws, slot := os.Getenv("CW_WS"), os.Getenv("CW_SLOT")
	if ws == "" || slot == "" {
		return nil, errors.New("este comando no corre dentro de una sesión de cw")
	}
	return findSession(map[string]any{"sesion": slot, "workspace": ws})
}

// cmdWhoAmI prints where the calling session is, read live (the user may have moved it): the
// deterministic answer to "do I run in cw, and where". It fails (exit 1) outside cw.
func cmdWhoAmI() error {
	s, err := caller()
	if err != nil {
		return err
	}
	out := map[string]any{"en_cw": true, "workspace": s.Workspace, "tab_index": s.TabIndex, "tab": s.Tab,
		"view": s.View, "id": s.ID, "name": s.Name, "kind": s.Kind, "dir": s.Dir, "bin": selfBin()}
	if s.Status != "" {
		out["status"] = s.Status
	}
	if s.Alias != "" {
		out["alias"] = s.Alias
	}
	if wss, err := mcpWorkspaces(s.Workspace); err == nil && len(wss) == 1 {
		out["workspace_title"], out["app"], out["workspace_dir"] = wss[0].Title, wss[0].App, wss[0].Dir
	}
	data, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(data))
	return nil
}

// cmdTool runs one of cw mcp's tools: cw tool <nombre> [--clave valor | --clave=valor | --bandera]…
// Without a name it lists them with their arguments. The workspace defaults to the caller's.
func cmdTool(args []string) error {
	tools := mcpTools()
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(toolHelp(tools))
		return nil
	}
	var tool *mcpTool
	for i := range tools {
		if tools[i].Name == args[0] {
			tool = &tools[i]
		}
	}
	if tool == nil {
		return fmt.Errorf("herramienta desconocida %q: cw tool las lista", args[0])
	}
	a, err := toolArgs(args[1:])
	if err != nil {
		return err
	}
	if _, ok := toolProps(*tool)["workspace"]; ok {
		callerWorkspace(a)
	}
	if (tool.Name == "sesion" || tool.Name == "pestana") && argStr(a, "accion") == "nueva" {
		if me, err := caller(); err == nil && resolveWorkspace(argStr(a, "workspace")) == me.Workspace {
			a["_padre"] = me.ID // the caller coordinates what it opens
			if tool.Name == "sesion" && argStr(a, "pestana") == "" {
				// A new session goes next to the caller, as a sibling subtab in its own tab.
				a["pestana"] = strconv.Itoa(me.TabIndex)
			}
		}
	}
	out, err := tool.run(a)
	if err != nil {
		return err
	}
	if argStr(a, "_padre") != "" {
		syncCoordinators(Tmux{WS: resolveWorkspace(argStr(a, "workspace"))})
	}
	if s, ok := out.(string); ok {
		fmt.Println(s)
		return nil
	}
	data, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(data))
	return nil
}

// toolArgs turns --key value pairs into the arguments of a tool. Numbers stay numbers and
// true/false become booleans, as a JSON client would send them.
func toolArgs(args []string) (map[string]any, error) {
	a := map[string]any{}
	for i := 0; i < len(args); i++ {
		k := args[i]
		if !strings.HasPrefix(k, "--") || len(k) < 3 {
			return nil, fmt.Errorf("argumento inesperado %q: usa --clave valor", k)
		}
		k = strings.TrimPrefix(k, "--")
		var v string
		if key, val, ok := strings.Cut(k, "="); ok {
			k, v = key, val
		} else if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
			i++
			v = args[i]
		} else {
			v = "true"
		}
		switch {
		case v == "true":
			a[k] = true
		case v == "false":
			a[k] = false
		default:
			if n, err := strconv.Atoi(v); err == nil && k != "sesion" && k != "nombre" && k != "titulo" {
				a[k] = float64(n)
			} else {
				a[k] = v
			}
		}
	}
	return a, nil
}

func toolProps(t mcpTool) map[string]any {
	p, _ := t.InputSchema["properties"].(map[string]any)
	return p
}

func toolHelp(tools []mcpTool) string {
	var b strings.Builder
	b.WriteString("uso: cw tool <nombre> [--clave valor]…   (workspace: por defecto el de la sesión)\n\n")
	for _, t := range tools {
		fmt.Fprintf(&b, "%s — %s\n", t.Name, t.Description)
		props := toolProps(t)
		keys := make([]string, 0, len(props))
		for k := range props {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			p, _ := props[k].(map[string]any)
			desc, _ := p["description"].(string)
			if enum, ok := p["enum"].([]string); ok {
				desc += " (" + strings.Join(enum, ", ") + ")"
			}
			fmt.Fprintf(&b, "    --%s  %s\n", k, desc)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// cmdSend types a message into another session. Unless --sin-respuesta, the target's final
// answer comes back to the caller as a message once it ends its turn.
func cmdSend(args []string) error {
	var target, ws, tab string
	reply := true
	var text []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--":
			text = args[i+1:]
			i = len(args)
		case a == "--sin-respuesta" || a == "--no-reply":
			reply = false
		case (a == "--workspace" || a == "--pestana" || a == "--tab") && i+1 < len(args):
			i++
			if a == "--workspace" {
				ws = args[i]
			} else {
				tab = args[i]
			}
		case strings.HasPrefix(a, "--"):
			return fmt.Errorf("opción desconocida %q", a)
		case target == "":
			target = a
		default:
			text = append(text, a)
		}
	}
	msg := strings.TrimSpace(strings.Join(text, " "))
	if msg == "-" {
		data, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
		if err != nil {
			return err
		}
		msg = strings.TrimSpace(string(data))
	}
	if target == "" || msg == "" {
		return errors.New("uso: cw send [--workspace W] [--pestana T] [--sin-respuesta] <sesión> -- <mensaje | ->")
	}
	a := map[string]any{"sesion": target, "workspace": ws, "pestana": tab}
	if ws == "" && tab == "" {
		// Prefer the caller's workspace; fall back to all of them when the name lives elsewhere.
		callerWorkspace(a)
		if _, err := findSession(a); err != nil {
			a["workspace"] = ""
		}
	}
	to, err := findSession(a)
	if err != nil {
		return err
	}
	from, ferr := caller()
	if ferr == nil && from.ID == to.ID {
		return errors.New("no puedes enviar un mensaje a la misma sesión que lo envía")
	}
	if reply && ferr != nil {
		reply = false
		fmt.Fprintln(os.Stderr, "aviso: fuera de una sesión de cw no hay a quién devolver la respuesta")
	}
	if reply && to.Kind != kindClaude {
		reply = false
		fmt.Fprintln(os.Stderr, "aviso: "+to.Name+" no es una sesión de Claude: no se devolverá su respuesta")
	}
	// The message goes as typed, with no header: who sent it lives on the target's pane.
	body := msg
	var undo func()
	if reply {
		// Armed before sending: a fast answer must not end its turn before the route exists.
		if undo, err = addReplyRoute(to, from); err != nil {
			return err
		}
		// Delegating work makes the sender its coordinator, unless it already has one or the
		// target coordinates the sender (a reply up the chain is not a delegation).
		if to.Parent == "" && from.Parent != to.ID && to.Workspace == from.Workspace {
			_, _ = Tmux{WS: to.Workspace}.Run("set", "-p", "-t", to.pane, "@cw_parent", from.ID)
			syncCoordinators(Tmux{WS: to.Workspace})
		}
	}
	if err := sendToSession(to, body); err != nil {
		if reply {
			undo()
		}
		return err
	}
	if reply {
		markSent(to, from)
		fmt.Printf("Enviado a %s (id %s). Su respuesta llegará a esta sesión como un mensaje nuevo cuando termine; no hace falta esperarla ni leerla.\n", to.Name, to.ID)
	} else {
		fmt.Printf("Enviado a %s (id %s).\n", to.Name, to.ID)
	}
	return nil
}

func routeKey(s *mcpSession) string { return s.Workspace + "/" + s.ID }

func replyRoutes(t Tmux, pane string) []string { return paneRoutes(t, pane, replyRouteOption) }

func paneRoutes(t Tmux, pane, option string) []string {
	v, err := t.Run("display", "-p", "-t", pane, "#{"+option+"}")
	if err != nil {
		return nil
	}
	return strings.Fields(v)
}

func setReplyRoutes(t Tmux, pane string, routes []string) error {
	return setPaneRoutes(t, pane, replyRouteOption, routes)
}

func setPaneRoutes(t Tmux, pane, option string, routes []string) error {
	if len(routes) == 0 {
		_, err := t.Run("set", "-p", "-u", "-t", pane, option)
		return err
	}
	_, err := t.Run("set", "-p", "-t", pane, option, strings.Join(routes, " "))
	return err
}

// without returns the routes that are not in skip.
func without(routes []string, skip ...string) []string {
	var keep []string
	for _, r := range routes {
		if !slices.Contains(skip, r) {
			keep = append(keep, r)
		}
	}
	return keep
}

// addReplyRoute makes from wait for an answer of to. undo leaves the route as it was, for a message
// that could not be sent: an earlier one may still be waiting for its answer.
func addReplyRoute(to, from *mcpSession) (undo func(), err error) {
	t := Tmux{WS: to.Workspace}
	defer lockRoutes(t, to.pane)()
	routes := replyRoutes(t, to.pane)
	key := routeKey(from)
	waiting := slices.Contains(routes, key)
	answered := slices.Contains(paneRoutes(t, to.pane, replyPartialOption), key)
	before := sentTimes(t, to.pane)[key]
	undo = func() {
		defer lockRoutes(t, to.pane)()
		setSentTime(t, to.pane, key, before)
		if !waiting {
			_ = setReplyRoutes(t, to.pane, without(replyRoutes(t, to.pane), key))
		} else if answered {
			_ = setPaneRoutes(t, to.pane, replyPartialOption, append(without(paneRoutes(t, to.pane, replyPartialOption), key), key))
		}
	}
	// A new message is owed its own answer, even if the previous one got a partial one.
	// Until markSent, any turn that ends may have missed it. A cw send that dies expires on its own.
	setSentTime(t, to.pane, key, time.Now().Add(sendingTime).UnixMilli())
	if answered {
		if err := setPaneRoutes(t, to.pane, replyPartialOption, without(paneRoutes(t, to.pane, replyPartialOption), key)); err != nil {
			return undo, err
		}
	}
	if waiting {
		return undo, nil
	}
	return undo, setReplyRoutes(t, to.pane, append(routes, key))
}

const sendingTime = 2 * time.Minute // longer than any send takes

// markSent notes that the message of from is in: submitted, or queued behind the current turn.
func markSent(to, from *mcpSession) {
	t := Tmux{WS: to.Workspace}
	defer lockRoutes(t, to.pane)()
	setSentTime(t, to.pane, routeKey(from), time.Now().UnixMilli())
}

func sentTimes(t Tmux, pane string) map[string]int64 {
	times := map[string]int64{}
	for _, r := range paneRoutes(t, pane, replySentOption) {
		if key, at, ok := strings.Cut(r, "@"); ok {
			times[key], _ = strconv.ParseInt(at, 10, 64)
		}
	}
	return times
}

func setSentTime(t Tmux, pane, key string, at int64) {
	times := sentTimes(t, pane)
	if times[key] = at; at == 0 {
		delete(times, key)
	}
	saveSentTimes(t, pane, times)
}

func saveSentTimes(t Tmux, pane string, times map[string]int64) {
	var list []string
	for key, at := range times {
		list = append(list, key+"@"+strconv.FormatInt(at, 10))
	}
	sort.Strings(list)
	_ = setPaneRoutes(t, pane, replySentOption, list)
}

// queuedSince reads in a Claude transcript the messages still queued when a turn ended, and returns
// when the first of them arrived; zero when there was none. Task notifications are not messages. An
// entry that outlives several turns belongs to a session that was closed with its queue.
func queuedSince(path string, ended time.Time) time.Time {
	if path == "" {
		return time.Time{}
	}
	f, err := os.Open(expandHome(path))
	if err != nil {
		return time.Time{}
	}
	defer f.Close()
	type message struct {
		at    time.Time
		text  string
		turns int
	}
	var queue []message
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		stop := bytes.Contains(sc.Bytes(), []byte(`"stop_hook_summary"`))
		if !stop && !bytes.Contains(sc.Bytes(), []byte(`"queue-operation"`)) {
			continue
		}
		var e struct {
			Type      string    `json:"type"`
			Subtype   string    `json:"subtype"`
			Operation string    `json:"operation"`
			Content   string    `json:"content"`
			Timestamp time.Time `json:"timestamp"`
		}
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.Timestamp.After(ended) {
			continue
		}
		switch {
		case e.Type == "system" && e.Subtype == "stop_hook_summary":
			for i := range queue {
				queue[i].turns++
			}
			queue = slices.DeleteFunc(queue, func(m message) bool { return m.turns > 3 })
		case e.Type != "queue-operation":
		case e.Operation == "enqueue":
			queue = append(queue, message{at: e.Timestamp, text: e.Content})
		case e.Operation == "popAll":
			queue = nil
		case len(queue) > 0: // dequeue takes the first one; remove names it
			i := max(0, slices.IndexFunc(queue, func(m message) bool { return e.Content != "" && m.text == e.Content }))
			queue = slices.Delete(queue, i, i+1)
		}
	}
	for _, m := range queue {
		if !strings.HasPrefix(m.text, "<task-notification>") {
			return m.at
		}
	}
	return time.Time{}
}

// lockRoutes serializes the changes to a pane's routes: several senders and the delivery of an
// answer may touch them at once. It returns the unlock.
func lockRoutes(t Tmux, pane string) func() {
	key := sha256.Sum256([]byte(t.WS + ":" + pane))
	lock, err := usageLock(fmt.Sprintf("routes-%x.lock", key[:12]), false)
	if err != nil {
		return func() {}
	}
	return func() { lock.Close() }
}

// pendingReply is what the Stop hook hands to the delivery process.
type pendingReply struct {
	FromWS   string   `json:"from_ws"`
	FromID   string   `json:"from_id"`
	FromName string   `json:"from_name"`
	Routes   []string `json:"routes"` // workspace/slot of each sender
	Text     string   `json:"text"`
	// Background is how many background tasks the turn left running: the answer is partial.
	Background int `json:"background,omitempty"`
}

// stopJob is a turn that ended, as its Stop hook saw it.
type stopJob struct {
	WS   string    `json:"ws"`
	Slot string    `json:"slot"`
	Pane string    `json:"pane"` // only for a session without a slot id
	At   time.Time `json:"at"`
	Hook hookInput `json:"hook"`
}

// A reply is on disk from the moment its turn ends until it was typed into whoever waits for it:
// stop-*.json is a turn whose answer still has to be routed, reply-*.json an answer for one sender.
// Each file has one cw _deliver, which locks it; retryReplies restarts the ones left without any.
const (
	stopFilePrefix  = "stop-"
	replyFilePrefix = "reply-"
	replyMaxAge     = 24 * time.Hour
)

func repliesDir() string { return filepath.Join(runDir(), "replies") }

func writeReplyFile(prefix string, v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(repliesDir(), 0o700); err != nil {
		return "", err
	}
	file := filepath.Join(repliesDir(), prefix+newUUID()+".json")
	return file, writeFileAtomic(file, data)
}

// queueStop hands a turn that ended to a process of its own, which finds who waits for the answer.
func queueStop(job stopJob) {
	if file, err := writeReplyFile(stopFilePrefix, job); err == nil {
		startDelivery(file)
	}
}

// startDelivery runs cw _deliver on its own, outside the hook; tests replace it.
var startDelivery = func(file string) {
	bin, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(bin, "_deliver", file)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

// lockReplyFile opens and locks a reply file; nil when another process has it or it is done.
func lockReplyFile(file string) *os.File {
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	if unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB) == nil {
		if _, err := os.Stat(file); err == nil {
			return f
		}
	}
	f.Close()
	return nil
}

// retryReplies runs from the periodic jobs: it restarts the deliveries whose process died, or gave
// up after an hour, and forgets the ones that nobody could take in a day.
func retryReplies() {
	files, _ := filepath.Glob(filepath.Join(repliesDir(), "*.json"))
	for _, file := range files {
		st, err := os.Stat(file)
		if err != nil || time.Since(st.ModTime()) < 10*time.Second {
			continue // its own process is starting
		}
		f := lockReplyFile(file)
		if f == nil {
			continue
		}
		expired := time.Since(st.ModTime()) > replyMaxAge
		if expired {
			_ = os.Remove(file)
		}
		f.Close()
		if !expired {
			startDelivery(file)
		}
	}
}

// routeStop turns a finished turn into one reply file per waiting sender, and only then clears
// the routes. An error leaves the file for retryReplies.
func routeStop(file string, job stopJob) error {
	t := Tmux{WS: job.WS}
	pane := job.Pane
	if job.Slot != "" {
		rows, err := t.Lines("list-panes", "-a", "-F", "#{pane_id}"+sep+"#{@cw_slot}")
		if err != nil {
			return err
		}
		pane = ""
		for _, r := range rows {
			if len(r) == 2 && r[1] == job.Slot {
				pane = r[0]
			}
		}
	}
	if pane != "" {
		value, err := t.Run("display", "-p", "-t", pane, "#{@cw_transfer}")
		if err != nil {
			return err
		}
		if transfer := transferFromOption(value); transfer != nil && job.Hook.SessionID == transfer.SessionID {
			pane = "" // the process that was replaced: whoever waits, waits for the new one
		}
	}
	var replies []string
	if pane != "" {
		if _, err := takeReply(t, pane, job.Hook, job.At, func(p *pendingReply) error {
			for _, r := range p.Routes {
				one := *p
				one.Routes = []string{r}
				reply, err := writeReplyFile(replyFilePrefix, one)
				if err != nil {
					return err
				}
				replies = append(replies, reply)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	_ = os.Remove(file)
	for _, r := range replies {
		startDelivery(r)
	}
	return nil
}

// takeReply returns the answer to deliver and clears the pane's route, or nil when nobody waits
// or the turn ended without saying anything (an interrupted turn keeps the route for the next).
// With background work running the route stays, and only senders without a partial answer get one.
// save stores the answer before the route goes; when it fails, the route stays.
func takeReply(t Tmux, pane string, in hookInput, ended time.Time, save func(*pendingReply) error) (*pendingReply, error) {
	defer lockRoutes(t, pane)()
	routes := replyRoutes(t, pane)
	background := len(in.BackgroundTasks)
	var partial []string
	if background > 0 {
		partial = paneRoutes(t, pane, replyPartialOption)
		routes = without(routes, partial...)
	}
	if len(routes) == 0 {
		return nil, nil
	}
	text := strings.TrimSpace(in.LastAssistantMessage)
	if text == "" {
		text = lastAssistantText(in.TranscriptPath)
	}
	if text == "" {
		return nil, nil
	}
	p := &pendingReply{FromWS: t.WS, Routes: routes, Text: text, Background: background}
	if rows, err := t.Lines("display", "-p", "-t", pane, "#{@cw_slot}"+sep+"#{@cw_alias}"); err == nil && len(rows) == 1 && len(rows[0]) == 2 {
		p.FromID, p.FromName = rows[0][0], rows[0][1]
	}
	if p.FromName == "" {
		p.FromName = p.FromID
	}
	if err := save(p); err != nil {
		return nil, err
	}
	// Messages this turn did not see keep their route, and are owed an answer of their own.
	seen := ended.UnixMilli()
	if queued := queuedSince(in.TranscriptPath, ended); !queued.IsZero() {
		seen = min(seen, queued.UnixMilli()-1)
	}
	times := sentTimes(t, pane)
	var unseen []string
	for _, r := range routes {
		if times[r] > seen {
			unseen = append(unseen, r)
		}
	}
	if background > 0 {
		_ = setPaneRoutes(t, pane, replyPartialOption, append(partial, without(routes, unseen...)...))
	} else {
		_ = setReplyRoutes(t, pane, unseen)
		_ = setPaneRoutes(t, pane, replyPartialOption, nil)
		for key := range times {
			if !slices.Contains(unseen, key) {
				delete(times, key)
			}
		}
		saveSentTimes(t, pane, times)
	}
	return p, nil
}

// lastAssistantText reads the text of the last assistant message in a Claude transcript (JSONL).
func lastAssistantText(path string) string {
	if path == "" {
		return ""
	}
	f, err := os.Open(expandHome(path))
	if err != nil {
		return ""
	}
	defer f.Close()
	var last string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var e struct {
			Type    string `json:"type"`
			Message struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.Type != "assistant" {
			continue
		}
		var blocks []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		var parts []string
		if json.Unmarshal(e.Message.Content, &blocks) == nil {
			for _, b := range blocks {
				if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
					parts = append(parts, b.Text)
				}
			}
		} else {
			var s string
			if json.Unmarshal(e.Message.Content, &s) == nil && strings.TrimSpace(s) != "" {
				parts = append(parts, s)
			}
		}
		if len(parts) > 0 {
			last = strings.Join(parts, "\n")
		}
	}
	return strings.TrimSpace(last)
}

const replyMaxBytes = 60 << 10

// cmdDeliver does the job of one reply file: it routes a turn that ended, or types a reply into its
// sender, retrying while it is asking the user something or is suspended, for up to an hour. The
// file goes away only when nobody is left to answer.
func cmdDeliver(args []string) error {
	if len(args) != 1 {
		return errors.New("uso: cw _deliver <archivo>")
	}
	file := args[0]
	lock := lockReplyFile(file)
	if lock == nil {
		return nil
	}
	defer lock.Close()
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if strings.HasPrefix(filepath.Base(file), stopFilePrefix) {
		var job stopJob
		if err := json.Unmarshal(data, &job); err != nil {
			return err
		}
		return routeStop(file, job)
	}
	var p pendingReply
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	text := p.Text
	if len(text) > replyMaxBytes {
		text = text[:replyMaxBytes] + "\n[…respuesta recortada; usa cw tool leer_sesion para ver el resto]"
	}
	body := fmt.Sprintf("[Respuesta de la sesión «%s» (id %s) a tu mensaje enviado con cw send.%s]\n\n%s", p.FromName, p.FromID, partialNote(p.Background), text)
	if left := deliverTo(p.Routes, body, time.Hour); len(left) > 0 {
		return fmt.Errorf("sin entregar a %s", strings.Join(left, ", "))
	}
	return os.Remove(file)
}

// partialNote tells the sender that more may come, and that a request in the answer is waiting now.
func partialNote(background int) string {
	if background == 0 {
		return ""
	}
	tasks := "1 proceso"
	if background > 1 {
		tasks = fmt.Sprintf("%d procesos", background)
	}
	return " Terminó su turno con " + tasks + " en segundo plano: si te pide algo, está esperando; si no, es un avance y su respuesta final llegará cuando no quede ninguno."
}

var deliveryRetry = 5 * time.Second

// deliverTo types body into each session of routes ("workspace/slot"), retrying while one is
// asking the user something or is suspended, until the deadline. A closed session is skipped, once
// it is missing several times in a row. It returns the sessions that did not get it.
func deliverTo(routes []string, body string, within time.Duration) []string {
	pending := routes
	missing := map[string]int{}
	deadline := time.Now().Add(within)
	for len(pending) > 0 && time.Now().Before(deadline) {
		var retry []string
		for _, r := range pending {
			ws, id, ok := strings.Cut(r, "/")
			if !ok {
				continue
			}
			s, err := findSession(map[string]any{"sesion": id, "workspace": ws})
			if err != nil {
				if errors.Is(err, errNoSession) {
					if missing[r]++; missing[r] >= 6 {
						continue // the session was closed: nobody to tell
					}
				}
				retry = append(retry, r) // its workspace is restarting, or tmux did not answer
				continue
			}
			missing[r] = 0
			if s.Status == "pregunta" || s.Status == "suspendida" {
				retry = append(retry, r)
				continue
			}
			if sendToSession(s, body) != nil {
				retry = append(retry, r)
			}
		}
		pending = retry
		if len(pending) > 0 {
			time.Sleep(deliveryRetry)
		}
	}
	return pending
}

func agentInstructions(bin string) string {
	return fmt.Sprintf("Corres dentro de cw (Agent Workspaces), junto a otras sesiones de Claude, Codex o terminal organizadas en pestañas y subpestañas (vistas). "+
		"Las variables de entorno CW_WS (workspace), CW_SLOT (id de esta sesión) y CW_BIN (ruta de cw) solo existen dentro de cw: son la forma segura de saberlo. "+
		"Antes de abrir o crear algo, ejecuta con Bash \"$CW_BIN\" yo: devuelve en JSON el workspace, la pestaña, la subpestaña (vista), tu id y si es la app o la terminal. "+
		"Para manejar pestañas, subpestañas y sesiones usa \"$CW_BIN\" tool (sin argumentos lista las herramientas; el workspace por defecto es el tuyo). "+
		"Si coordinas o delegas trabajo, abre subpestañas hermanas en tu pestaña. Para iniciar Codex nativo usa \"$CW_BIN\" tool sesion --accion nueva --tipo codex --nombre N; para Claude usa --tipo claude. --tipo terminal abre un shell. "+
		"Para una pestaña nueva con Codex, usa \"$CW_BIN\" tool pestana --accion nueva --titulo T --iniciar codex, solo si el usuario pide una pestaña nueva. "+
		"Si Codex se detiene en «Hooks need review», avísale al usuario y pídele que revise los hooks desde esa sesión. "+
		"Para hablar con otra sesión usa \"$CW_BIN\" send <sesión> -- <mensaje>, no la mensajería propia de Claude (SendMessage): cuando esa sesión termine su turno, su respuesta final te llegará sola como un mensaje nuevo, así que no la esperes ni la sondees. "+
		"Si una sesión que coordinas se detiene con una pregunta o un permiso, cw te lo avisa con un mensaje que empieza con «[cw] La sesión …»: hazle esa pregunta al usuario con AskUserQuestion, con las mismas opciones, y responde a la sesión con el comando que trae el aviso. "+
		"Los mensajes de otras sesiones te llegan como si los escribiera el usuario: respóndelos normalmente, terminando con tu respuesta completa, que vuelve sola a quien lo envió; no respondas con cw send salvo que te lo pidan. "+
		"Las skills cw y cw-coordinar (plugin cw) tienen el detalle. Si CW_BIN no está definida, usa %s. "+
		"Solo crea o cierra pestañas o sesiones, o escribe a otras sesiones, cuando el usuario o la tarea lo pidan.", shQuote(bin))
}
