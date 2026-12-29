package prompt

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vmartinv/opensnitch-zenity/internal/i18n"
	"github.com/vmartinv/opensnitch-zenity/internal/rules"
	pb "github.com/vmartinv/opensnitch-zenity/proto"
)

func TestMain(m *testing.M) {
	i18n.T = i18n.English // whatever the locale
	os.Exit(m.Run())
}

// inEveryLanguage runs f once per language.
func inEveryLanguage(t *testing.T, f func(t *testing.T)) {
	defer func() { i18n.T = i18n.English }()
	for name, m := range map[string]*i18n.Messages{"en": i18n.English, "ja": i18n.Japanese} {
		i18n.T = m
		t.Run(name, f)
	}
}

func conn() *pb.Connection {
	return &pb.Connection{
		Protocol: "tcp", DstIp: "93.184.216.34", DstHost: "example.com", DstPort: 443,
		UserId: 0, ProcessId: 42, ProcessPath: "/usr/bin/curl", ProcessArgs: []string{"curl", "https://example.com"},
	}
}

func TestTextEscapesMarkup(t *testing.T) {
	c := conn()
	c.ProcessPath = `/tmp/<span foreground="red">x</span>&`
	c.DstHost = "<b>evil</b>"
	c.ProcessArgs = []string{"a'b\"c", "\x1b[31m"}
	text := Text(c)
	for _, bad := range []string{"<span", "<b>evil", "a'b", "\x1b"} {
		if strings.Contains(text, bad) {
			t.Errorf("text contains unescaped %q:\n%s", bad, text)
		}
	}
	for _, good := range []string{"&lt;span", "&amp;", "&lt;b&gt;evil", "root (0)"} {
		if !strings.Contains(text, good) {
			t.Errorf("text lacks %q:\n%s", good, text)
		}
	}
}

func TestPlainTextHasNoMarkup(t *testing.T) {
	c := conn()
	c.DstHost = "<b>a&b</b>"
	want := "/usr/bin/curl wants to connect to\n<b>a&b</b> (93.184.216.34) port 443/tcp\n\nCommand: curl https://example.com\nUser: root (0)   PID: 42"
	if got := PlainText(c); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestWrappedProgramIsNamed(t *testing.T) {
	c := conn()
	c.ProcessPath, c.ProcessArgs = "/usr/bin/passt.avx2", strings.Fields("pasta --config-net -- bwrap --args 9 -- <b>a_b --resume")
	const want = "<b>/usr/bin/passt.avx2</b> running <b>&lt;b&gt;a_b</b> "
	for _, text := range []string{Text(c), shortText(c)} {
		if !strings.HasPrefix(text, want) {
			t.Errorf("got %q", text)
		}
	}
	if l := labelFor(scopeOptions(c, "allow"), rules.ScopeWrappedHost); l != "<b>a__b in pasta _to example.com only" {
		t.Errorf("label %q", l)
	}
	d := scopeArgs(c, "allow", scopeOptions(c, "allow"), time.Second)
	if keys := strings.Join(shortcuts(d), ""); keys != "pbatce" {
		t.Errorf("shortcuts %q", keys)
	}
}

func TestLongCommands(t *testing.T) {
	c := conn()
	for _, tt := range []struct {
		runes, shown int
		width        string
	}{
		{100, 100, "--width=520"},
		{1500, 1500, "--width=900"},
		{5000, maxCommand, "--width=900"},
	} {
		c.ProcessArgs = []string{strings.Repeat("é", tt.runes-1) + "Z"}
		text := Text(c)
		if n := strings.Count(text, "é") + strings.Count(text, "Z"); n != tt.shown {
			t.Errorf("%d runes: showed %d, want %d", tt.runes, n, tt.shown)
		}
		if !strings.Contains(text, "Z\nUser:") {
			t.Errorf("%d runes: the end of the command is not shown", tt.runes)
		}
		if hidden := fmt.Sprintf("%d characters hidden", tt.runes-tt.shown); strings.Contains(text, hidden) != (tt.runes > tt.shown) {
			t.Errorf("%d runes: wrong note about hidden characters", tt.runes)
		}
		if !strings.Contains(PlainText(c), "Command: "+c.ProcessArgs[0]+"\n") {
			t.Errorf("%d runes: Copy details lacks the exact command", tt.runes)
		}
		if d := scopeArgs(c, "allow", scopeOptions(c, "allow"), time.Second); !slices.Contains(d.args, tt.width) {
			t.Errorf("%d runes: args lack %s", tt.runes, tt.width)
		}
	}
}

func TestDecisionDialogStaysSmall(t *testing.T) {
	c := conn()
	c.ProcessArgs = []string{"pasta", strings.Repeat("é", 5000), "END"}
	args := strings.Join(decisionArgs(c, time.Second).args, "\n")
	if n := strings.Count(args, "é"); n > shortCommand {
		t.Errorf("showed %d runes of the command, want at most %d", n, shortCommand)
	}
	for _, want := range []string{"--width=360", "<small>pasta é", " […] ", " END</small>"} {
		if !strings.Contains(args, want) {
			t.Errorf("args lack %q", want)
		}
	}
}

func TestBreakable(t *testing.T) {
	x := strings.Repeat("x", maxUnbroken)
	for in, want := range map[string]string{
		x + " " + x: x + " " + x,
		x + "yz":    x + "\u200byz",
	} {
		if got := breakable(in, maxUnbroken); got != want {
			t.Errorf("breakable(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDecisionDialogClosingDenies(t *testing.T) {
	d := decisionArgs(conn(), 30*time.Second)
	args := strings.Join(d.args, "\n")
	for _, want := range []string{"--question", "--timeout=30", "--cancel-label=_Deny once", "--ok-label=_Allow once", "--extra-button=_More…"} {
		if !strings.Contains(args, want) {
			t.Errorf("args lack %q", want)
		}
	}
	if slices.Contains(d.args, "--default-cancel") {
		t.Error("Enter should pick Allow once")
	}
	if n := strings.Count(args, "--extra-button="); n != 1 {
		t.Errorf("%d extra buttons; more than one does not fit in a row", n)
	}
}

func TestMoreDialogEnterIsBack(t *testing.T) {
	d := moreArgs(conn(), "", 30*time.Second)
	if !slices.Contains(d.args, "--default-cancel") || d.cancel != i18n.T.Back {
		t.Errorf("default is not %q: %v", i18n.T.Back, d.args)
	}
	for _, b := range []string{i18n.T.AllowAlways, i18n.T.DenyAlways} {
		if !slices.Contains(d.args, "--extra-button="+b) {
			t.Errorf("args lack button %q", b)
		}
	}
}

func TestShortText(t *testing.T) {
	c := conn()
	c.UserId = uint32(os.Getuid())
	if got, want := shortText(c), "<b>/usr/bin/curl</b> to\n<b>example.com</b> port 443/tcp\n<small>curl https://example.com</small>"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	c.UserId++
	if !strings.Contains(shortText(c), "\nUser: ") {
		t.Error("another user's connection does not name the user")
	}
	c.ProcessPath, c.DstHost, c.ProcessArgs = "/tmp/<i>&", "", nil
	if got := shortText(c); !strings.HasPrefix(got, "<b>/tmp/&lt;i&gt;&amp;</b> to\n<b>93.184.216.34</b> port 443/tcp\nUser: ") {
		t.Errorf("got %q", got)
	}
}

func TestScopeLabelsAreDistinctAndClean(t *testing.T) {
	c := conn()
	c.ProcessPath = "/tmp/Any program\nfake"
	c.DstHost = ""
	opts := scopeOptions(c, "allow")
	seen := map[string]bool{}
	for _, o := range opts {
		if strings.ContainsAny(o.label, "\n\r") || seen[o.label] {
			t.Errorf("bad label %q", o.label)
		}
		seen[o.label] = true
	}
	if l := labelFor(opts, rules.ScopeHost); !strings.Contains(l, "93.184.216.34") {
		t.Errorf("host label should fall back to IP: %q", l)
	}
}

func TestScopeOptionsPerProgram(t *testing.T) {
	const (
		ch = rules.ScopeCommandHost
		c  = rules.ScopeCommand
		ph = rules.ScopeProgramHost
		p  = rules.ScopeProgram
		h  = rules.ScopeHost
		wh = rules.ScopeWrappedHost
		w  = rules.ScopeWrapped
	)
	claude := strings.Fields("pasta --config-net -- bwrap --args 9 -- claude --resume")
	tests := []struct {
		name, action, path string
		args               []string
		want               []rules.Scope
	}{
		{"normal program", "allow", "/usr/bin/curl", []string{"curl", "x"}, []rules.Scope{ch, c, ph, p, h}},
		{"unknown command", "allow", "/usr/bin/curl", nil, []rules.Scope{ph, p, h}},
		{"script", "allow", "/usr/bin/python3.14", []string{"python3", "/a.py"}, []rules.Scope{ch, c, ph, h}},
		{"bare interpreter", "allow", "/usr/bin/bash", []string{"bash"}, []rules.Scope{ch, ph, h}},
		{"deny script", "deny", "/usr/bin/python3.14", []string{"python3", "/a.py"}, []rules.Scope{ch, c, ph, p, h}},
		{"sandbox helper", "allow", "/usr/bin/passt.avx2", []string{"pasta", "--config-net"}, []rules.Scope{ch, c, ph, h}},
		{"known program in sandbox", "allow", "/usr/bin/passt.avx2", claude, []rules.Scope{ch, c, wh, w, h}},
		{"deny known program in sandbox", "deny", "/usr/bin/passt.avx2", claude, []rules.Scope{ch, c, wh, w, h}},
		{"deny sandbox helper", "deny", "/usr/bin/passt.avx2", []string{"pasta", "--config-net"}, []rules.Scope{ch, c, ph, p, h}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cn := conn()
			cn.ProcessPath, cn.ProcessArgs = tt.path, tt.args
			var got []rules.Scope
			for _, o := range scopeOptions(cn, tt.action) {
				got = append(got, o.scope)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// shortcuts returns the Alt letters of a dialog's buttons.
func shortcuts(d dialog) (keys []string) {
	for _, a := range d.args {
		name, l, _ := strings.Cut(a, "=")
		if name == "--ok-label" || name == "--cancel-label" || name == "--extra-button" {
			_, after, _ := strings.Cut(strings.ReplaceAll(l, "__", ""), "_")
			keys = append(keys, strings.ToLower(after[:min(1, len(after))]))
		}
	}
	return keys
}

func TestEveryButtonHasItsOwnShortcut(t *testing.T) { inEveryLanguage(t, testShortcuts) }

func testShortcuts(t *testing.T) {
	c := conn()
	c.ProcessPath, c.DstHost = "/usr/bin/my_prog", "_dns.a_b.example"
	for _, d := range []dialog{decisionArgs(c, time.Second), pauseArgs(time.Second), moreArgs(c, "", time.Second), scopeArgs(c, "allow", scopeOptions(c, "allow"), time.Second)} {
		seen := map[string]bool{}
		for _, k := range shortcuts(d) {
			if k == "" || seen[k] {
				t.Errorf("missing or repeated shortcut %q in %q", k, d.args)
			}
			seen[k] = true
		}
	}
	l := labelFor(scopeOptions(c, "allow"), rules.ScopeProgramHost)
	if !strings.Contains(l, "my__prog ") || !strings.Contains(l, " __dns.a__b.example ") {
		t.Errorf("label %q does not show underscores", l)
	}
}

// fakeZenity answers successive invocations with the given shell snippets
// and logs each invocation's arguments.
func fakeZenity(t *testing.T, answers ...string) (path, logFile string) {
	dir := t.TempDir()
	logFile = filepath.Join(dir, "calls")
	var script strings.Builder
	script.WriteString("#!/bin/sh\n")
	counter := filepath.Join(dir, "count")
	fmt.Fprintf(&script, "printf '%%s\\n' \"$*\" >> '%s'\n", logFile)
	fmt.Fprintf(&script, "echo >> '%s'; n=$(wc -l < '%s')\n", counter, counter)
	for i, a := range answers {
		fmt.Fprintf(&script, "if [ \"$n\" = %d ]; then %s; fi\n", i+1, a)
	}
	script.WriteString("exit 99\n")
	path = filepath.Join(dir, "zenity")
	if err := os.WriteFile(path, []byte(script.String()), 0o755); err != nil {
		t.Fatal(err)
	}
	return path, logFile
}

const (
	pressOK     = "exit 0"
	pressCancel = "exit 1"
	timeout     = "exit 5"
)

func press(label string) string { return fmt.Sprintf("echo '%s'; exit 1", label) }

func labelFor(opts []scopeOption, s rules.Scope) string {
	for _, o := range opts {
		if o.scope == s {
			return o.label
		}
	}
	return ""
}

func TestPrompt(t *testing.T) { inEveryLanguage(t, testPrompt) }

func testPrompt(t *testing.T) {
	opts := scopeOptions(conn(), "allow")
	tests := []struct {
		name    string
		answers []string
		want    Choice
		dialogs int
	}{
		{"allow once", []string{pressOK}, Choice{"allow", "once", rules.ScopeProgram}, 1},
		{"deny once", []string{pressCancel}, Choice{"deny", "once", rules.ScopeProgram}, 1},
		{"allow always, any host", []string{press(i18n.T.More), press(i18n.T.AllowAlways), press(labelFor(opts, rules.ScopeProgram))}, Choice{"allow", "always", rules.ScopeProgram}, 3},
		{"allow always, this host", []string{press(i18n.T.More), press(i18n.T.AllowAlways), press(labelFor(opts, rules.ScopeProgramHost))}, Choice{"allow", "always", rules.ScopeProgramHost}, 3},
		{"allow always, this command", []string{press(i18n.T.More), press(i18n.T.AllowAlways), press(labelFor(opts, rules.ScopeCommand))}, Choice{"allow", "always", rules.ScopeCommand}, 3},
		{"allow always, this command and host", []string{press(i18n.T.More), press(i18n.T.AllowAlways), press(labelFor(opts, rules.ScopeCommandHost))}, Choice{"allow", "always", rules.ScopeCommandHost}, 3},
		{"deny always, any program (OK button)", []string{press(i18n.T.More), press(i18n.T.DenyAlways), pressOK}, Choice{"deny", "always", rules.ScopeHost}, 3},
		{"always, back, deny once", []string{press(i18n.T.More), press(i18n.T.DenyAlways), pressCancel, pressCancel, pressCancel}, Choice{"deny", "once", rules.ScopeProgram}, 5},
		{"always, back, always again", []string{press(i18n.T.More), press(i18n.T.DenyAlways), pressCancel, press(i18n.T.AllowAlways), press(labelFor(opts, rules.ScopeProgramHost))},
			Choice{"allow", "always", rules.ScopeProgramHost}, 5},
		{"pause", []string{press(i18n.T.More), press(i18n.T.Pause), press(i18n.T.Pause4Hours)}, Choice{"allow", "4h", rules.ScopeEverything}, 3},
		{"pause 5 minutes (OK button)", []string{press(i18n.T.More), press(i18n.T.Pause), pressOK}, Choice{"allow", "5m", rules.ScopeEverything}, 3},
		{"pause, back, back, deny once", []string{press(i18n.T.More), press(i18n.T.Pause), pressCancel, pressCancel, pressCancel}, Choice{"deny", "once", rules.ScopeProgram}, 5},
		{"always then scope timeout", []string{press(i18n.T.More), press(i18n.T.AllowAlways), timeout}, Choice{"allow", "once", rules.ScopeProgram}, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, calls := fakeZenity(t, tt.answers...)
			z := &Zenity{Path: path, Timeout: time.Second}
			got, err := z.Prompt(context.Background(), conn())
			if err != nil || got != tt.want {
				t.Fatalf("got %v, %v; want %v", got, err, tt.want)
			}
			log, _ := os.ReadFile(calls)
			if n := strings.Count(string(log), "--question"); n != tt.dialogs {
				t.Errorf("showed %d dialogs, want %d", n, tt.dialogs)
			}
		})
	}
}

func TestPromptCopyDetails(t *testing.T) {
	for _, tt := range []struct {
		name    string
		copyErr error
		note    string
	}{
		{"ok", nil, "Copied to clipboard."},
		{"fails", errors.New("wl-copy: not found"), "Copy failed: wl-copy: not found"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path, calls := fakeZenity(t, press(i18n.T.More), press(i18n.T.Copy), pressCancel, pressOK)
			var copied string
			z := &Zenity{Path: path, Timeout: time.Second, Copy: func(_ context.Context, text string) error {
				copied = text
				return tt.copyErr
			}}
			got, err := z.Prompt(context.Background(), conn())
			if want := (Choice{"allow", "once", rules.ScopeProgram}); err != nil || got != want {
				t.Fatalf("got %v, %v; want %v", got, err, want)
			}
			if copied != PlainText(conn()) {
				t.Errorf("copied %q", copied)
			}
			log, _ := os.ReadFile(calls)
			if dialogs := strings.Split(strings.TrimSpace(string(log)), "\n--question"); len(dialogs) != 4 ||
				strings.Contains(dialogs[1], tt.note) || !strings.Contains(dialogs[2], tt.note) {
				t.Errorf("want 4 dialogs, the third noting %q:\n%s", tt.note, log)
			}
		})
	}
}

func TestPromptWithoutProcessSkipsScope(t *testing.T) {
	c := conn()
	c.ProcessPath = ""
	path, _ := fakeZenity(t, press(i18n.T.More), press(i18n.T.AllowAlways))
	got, err := (&Zenity{Path: path, Timeout: time.Second}).Prompt(context.Background(), c)
	want := Choice{"allow", "always", rules.ScopeHost}
	if err != nil || got != want {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
}

func TestPromptErrors(t *testing.T) {
	tests := []struct {
		name    string
		answers []string
		timeout time.Duration
		isTO    bool
	}{
		{"zenity timeout", []string{"echo junk; exit 5"}, time.Second, true},
		{"hung zenity", []string{"sleep 10"}, 0, true},
		{"zenity timeout after More", []string{press(i18n.T.More), timeout}, time.Second, true},
		{"unknown button", []string{press("Something else")}, time.Second, false},
		{"unknown scope", []string{press(i18n.T.More), press(i18n.T.AllowAlways), press("nope")}, time.Second, false},
		{"zenity crash", []string{"exit 255"}, time.Second, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, _ := fakeZenity(t, tt.answers...)
			_, err := (&Zenity{Path: path, Timeout: tt.timeout}).Prompt(context.Background(), conn())
			if err == nil || errors.Is(err, ErrTimeout) != tt.isTO {
				t.Errorf("err = %v, want timeout=%v", err, tt.isTO)
			}
		})
	}
	if _, err := (&Zenity{Path: "/nonexistent/zenity", Timeout: time.Second}).Prompt(context.Background(), conn()); err == nil {
		t.Error("missing zenity should fail")
	}
}

func TestScopeDialogEnterIsBack(t *testing.T) {
	d := scopeArgs(conn(), "allow", scopeOptions(conn(), "allow"), 30*time.Second)
	if !slices.Contains(d.args, "--default-cancel") || d.cancel != i18n.T.Back {
		t.Errorf("scope dialog default is not %q: %v", i18n.T.Back, d.args)
	}
}
