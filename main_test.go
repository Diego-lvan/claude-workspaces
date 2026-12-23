package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestMain keeps the tests away from the user's cw. cw starts itself for some jobs (cw _panel,
// cw _deliver…); in a test that is this binary, which would run the whole suite again, and each run
// would start more; it idles for a while instead, so a pane that runs it stays open. It also gives every test a data and config dir of its own by default.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && strings.HasPrefix(os.Args[1], "_") {
		time.Sleep(15 * time.Second) // closing the pane ends it sooner
		os.Exit(0)
	}
	dir, err := os.MkdirTemp("", "cw-test-")
	if err != nil {
		panic(err)
	}
	// Their tmux sockets too: cw asks every socket it finds whether its server is alive, so the dead
	// ones that tests leave behind slow down the real cw. Socket paths are short: not in TMPDIR.
	sockets, err := os.MkdirTemp("/tmp", "cwt-")
	if err != nil {
		panic(err)
	}
	for name, value := range map[string]string{"TMUX_TMPDIR": sockets, "CW_DATA_DIR": dir + "/data", "CW_CONFIG_DIR": dir + "/config",
		"CW_WS": "", "CW_SLOT": "", "TMUX": "", "TMUX_PANE": ""} {
		os.Setenv(name, value)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.RemoveAll(sockets)
	os.Exit(code)
}
