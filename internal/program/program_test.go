package program

import (
	"regexp"
	"strings"
	"testing"
)

const passt = "/usr/bin/passt.avx2"

func TestFindWrapped(t *testing.T) {
	const opts = "pasta -q -4 --config-net --pass-fds --dns-forward 169.254.1.1 -t 127.0.0.1/auto "
	for cmd, want := range map[string]string{
		opts + "-- bwrap --args 9 -- claude --resume":            "claude",
		opts + "bwrap --args 9 -- claude":                        "claude",
		opts + "bwrap --args 9 /opt/bin/claude -- x":             "claude",
		opts + "/usr/bin/curl -- claude":                         "curl",
		"pasta --mtu=1500 -t80 curl":                             "curl",
		opts + "-- bwrap --ro-bind / / -- python3 /a/sync.py -v": "python3 sync.py",
		// Not certain, or says nothing.
		opts + "--new-option claude curl":       "",
		opts + "-- bwrap --new-option claude x": "",
		opts + "-- bash -c claude":              "",
		opts + "-- python3":                     "",
		opts + "-- env claude":                  "",
		opts + "--":                             "",
		opts:                                    "",
		opts + "--dns":                          "",
		"pasta --config-net 1234":               "",
		"passt -f -- claude":                    "",
		"curl -- claude":                        "",
	} {
		w, ok := FindWrapped(passt, strings.Fields(cmd))
		if ok != (want != "") || w.Name != want {
			t.Errorf("%s\n got %q, %v; want %q", cmd, w.Name, ok, want)
		}
		if ok && !regexp.MustCompile(w.Pattern).MatchString(strings.TrimSpace(cmd)) {
			t.Errorf("%q does not match its own command %q", w.Pattern, cmd)
		}
	}
	if _, ok := FindWrapped("/tmp/evil", strings.Fields("pasta -- claude")); ok {
		t.Error("only a real helper wraps programs")
	}
	if _, ok := FindWrapped(passt, nil); ok {
		t.Error("no arguments, no program")
	}
}

func TestWrappedPattern(t *testing.T) {
	w, ok := FindWrapped(passt, strings.Fields("pasta -q --dns 1.1.1.1 -- bwrap --args 9 -- claude --resume"))
	if !ok {
		t.Fatal("not recognized")
	}
	re := regexp.MustCompile(w.Pattern)
	for cmd, want := range map[string]bool{
		"pasta -q --dns 9.9.9.9 -- bwrap --args 12 -- claude":        true,
		"pasta -q --dns 1.1.1.1 -- bwrap --args 9 -- claude -p a\nb": true,
		"pasta -q --dns 1.1.1.1 -- bwrap --args 9 -- claude-evil":    false,
		"pasta -q --dns 1.1.1.1 -- bwrap --args 9 -- /tmp/claude":    false,
		"pasta -q --dns 1.1.1.1 -- bwrap --args 9 -- evil -- claude": false,
		"pasta -q --dns 1.1.1.1 -- evil -- bwrap --args 9 -- claude": false,
		"pasta -q --dns 1.1.1.1 -- bwrap --args 9 evil -- claude":    false,
		"pasta -q -- bwrap --args 9 -- claude":                       false,
		"evil pasta -q --dns 1.1.1.1 -- bwrap --args 9 -- claude":    false,
	} {
		if re.MatchString(cmd) != want {
			t.Errorf("match %q = %v, want %v", cmd, !want, want)
		}
	}
}

func TestProgramKinds(t *testing.T) {
	for _, name := range []string{"python3", "python3.14", "python3.14t", "pypy3.10", "node", "bash", "sh", "perl5.42.0",
		"lua5.4", "luajit-2.1.1795877850", "ruby", "deno", "java", "electron39", "wine64-preloader"} {
		if !IsInterpreter("/usr/bin/" + name) {
			t.Errorf("%s should be an interpreter", name)
		}
	}
	for _, name := range []string{"curl", "ssh", "shotwell", "nodemon", "firefox", "python-build", "passt"} {
		if IsInterpreter("/usr/bin/" + name) {
			t.Errorf("%s should not be an interpreter", name)
		}
	}
	for name, want := range map[string]bool{"passt": true, "passt.avx2": true, "pasta": true, "slirp4netns": true, "passt-repair": false, "curl": false} {
		if IsNetworkHelper("/usr/bin/"+name) != want {
			t.Errorf("IsNetworkHelper(%s) != %v", name, want)
		}
	}
}
