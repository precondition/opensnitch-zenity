package notify

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vmartinv/opensnitch-zenity/internal/i18n"
)

func TestPaused(t *testing.T) {
	i18n.T = i18n.English
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := "#!/bin/sh\necho \"$*\" >> '" + calls + "'\ncase \"$*\" in *--action*) echo 42; sleep 0.1; echo resume;; esac\n"
	old := Command
	t.Cleanup(func() { Command = old })
	Command = filepath.Join(dir, "notify-send")
	if err := os.WriteFile(Command, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	resumed := make(chan struct{})
	ended := Paused(time.Now().Add(time.Hour), func() { close(resumed) })
	select {
	case <-resumed:
	case <-time.After(5 * time.Second):
		t.Fatal("the button did nothing")
	}
	ended()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		log, _ := os.ReadFile(calls)
		if strings.Contains(string(log), "--replace-id=42 OpenSnitch is active again") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the notification was not replaced:\n%s", log)
		}
	}
}

func TestPausedWithoutNotifySend(t *testing.T) {
	old := Command
	t.Cleanup(func() { Command = old })
	Command = "/nonexistent/notify-send"
	Paused(time.Now(), func() { t.Error("resumed") })()
}
