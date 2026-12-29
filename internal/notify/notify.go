// Package notify shows desktop notifications with notify-send.
package notify

import (
	"bufio"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/vmartinv/opensnitch-zenity/internal/i18n"
	"github.com/vmartinv/opensnitch-zenity/internal/log"
)

// Command is notify-send, or a stand-in for tests.
var Command = "notify-send"

func send(args ...string) *exec.Cmd {
	return exec.Command(Command, append([]string{"--app-name=OpenSnitch"}, args...)...)
}

// Show shows a notification and does not wait for it.
func Show(summary, body string) {
	cmd := send(summary, body)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

// Paused shows a notification that stays until the pause is over, so that it
// is not forgotten, with a button that calls resume. Call ended when it is.
func Paused(until time.Time, resume func()) (ended func()) {
	cmd := send("--urgency=critical", "--print-id", "--action=resume="+i18n.T.ResumeNow,
		i18n.T.PausedSummary, fmt.Sprintf(i18n.T.PausedBody, until.Format("15:04")))
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		log.Warn("Cannot show that OpenSnitch is paused: %s", err)
		return func() {}
	}

	var mu sync.Mutex
	id := ""
	go func() {
		// The first line is the notification's id, the next the button pressed.
		for lines := bufio.NewScanner(out); lines.Scan(); {
			line := strings.TrimSpace(lines.Text())
			if line == "resume" {
				resume()
				continue
			}
			mu.Lock()
			id = line
			mu.Unlock()
		}
		cmd.Wait()
	}()
	return func() {
		mu.Lock()
		defer mu.Unlock()
		args := []string{i18n.T.ResumedSummary, i18n.T.ResumedBody}
		if id != "" {
			args = append([]string{"--replace-id=" + id}, args...)
		}
		again := send(args...)
		if again.Start() == nil {
			go again.Wait()
		}
	}
}
