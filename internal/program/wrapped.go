package program

import (
	"path/filepath"
	"regexp"
	"strings"
)

// Wrapped is the program a sandbox helper was started to run, as in
// "pasta --config-net -- bwrap --args 9 -- claude --resume".
type Wrapped struct {
	Name string // for display: "claude", or "python3 sync.py"
	// Pattern is a regular expression for the helper's command line: the same
	// options with any values, then this program with any arguments.
	Pattern string
}

// syntax maps a wrapper's options to how many values each takes.
type syntax map[string]int

func options(byValues ...string) syntax {
	s := syntax{}
	for n, names := range byValues {
		for _, name := range strings.Fields(names) {
			s[name] = n
		}
	}
	return s
}

var wrappers = map[string]syntax{
	// passt 2026_12_23, conf.c
	"pasta": options(
		`-d -q -f -e -h -4 -6 -1 --debug --quiet --foreground --stderr --help --no-tcp --no-udp --no-icmp
		--no-dhcp --no-dhcpv6 --no-ndp --no-ra --no-splice --splice-only --freebind --no-map-gw --ipv4-only
		--ipv6-only --one-off --dhcp-dns --no-dhcp-dns --dhcp-search --no-dhcp-search --no-netns-quit
		--trace --version --config-net --no-copy-routes --no-copy-addrs --netns-only --host-lo-to-ns-lo
		--chroot-fallback --no-pidns --pass-fds`,
		`-l -s -c -F -I -p -P -m -a -n -M -g -i -o -D -S -H -t -u -T -U --log-file --socket --fd --ns-ifname
		--pcap --pid --mtu --address --netmask --mac-addr --gateway --interface --outbound --dns --search
		--hostname --tcp-ports --udp-ports --tcp-ns --udp-ns --userns --netns --ns-mac-addr --dns-forward
		--runas --log-size --outbound-if4 --outbound-if6 --map-host-loopback --map-guest-addr --dns-host
		--fqdn --stats --conf-path --dhcp-opt --dhcp-boot --dhcpv6-opt`),
	// bubblewrap 0.13.1, bwrap --help
	"bwrap": options(
		`--level-prefix --unshare-all --share-net --unshare-user --unshare-user-try --unshare-ipc
		--unshare-pid --unshare-net --unshare-uts --unshare-cgroup --unshare-cgroup-try --disable-userns
		--assert-userns-disabled --clearenv --new-session --die-with-parent --as-pid-1
		--not-a-security-boundary`,
		`--args --argv0 --userns --userns2 --pidns --uid --gid --hostname --chdir --unsetenv --lock-file
		--sync-fd --remount-ro --overlay-src --tmp-overlay --ro-overlay --exec-label --file-label --proc
		--dev --tmpfs --mqueue --dir --seccomp --add-seccomp-fd --block-fd --userns-block-fd --info-fd
		--json-status-fd --cap-add --cap-drop --perms --size`,
		`--setenv --bind --bind-try --dev-bind --dev-bind-try --ro-bind --ro-bind-try --bind-fd
		--ro-bind-fd --file --bind-data --ro-bind-data --symlink --chmod`,
		`--overlay`),
}

// launchers run whatever they are told to, so their name says nothing.
var launchers = regexp.MustCompile(`^(?:env|sudo|doas|nice|ionice|chrt|taskset|timeout|nohup|setsid|setpriv|` +
	`stdbuf|xargs|flock|script|strace|unshare|nsenter|firejail|systemd-run|tini|dumb-init|catatonit)$`)

// FindWrapped returns the program that pasta was started to run, looking
// through bwrap. ok is false when that is not certain: an unknown option may
// take a value, and mistaking one for the program would name the wrong one.
func FindWrapped(path string, args []string) (w Wrapped, ok bool) {
	if !IsNetworkHelper(path) || len(args) == 0 || strings.TrimSuffix(filepath.Base(args[0]), ".avx2") != "pasta" {
		return Wrapped{}, false
	}
	pattern := []string{regexp.QuoteMeta(args[0])}
	opts := wrappers["pasta"]
	for {
		skipped, rest, ok := opts.skip(args[1:])
		if !ok || len(rest) == 0 || rest[0] == "" {
			return Wrapped{}, false
		}
		pattern = append(pattern, skipped...)
		args = rest
		pattern = append(pattern, regexp.QuoteMeta(args[0]))
		if opts = wrappers[filepath.Base(args[0])]; opts == nil {
			break
		}
	}
	w.Name = filepath.Base(args[0])
	switch {
	case launchers.MatchString(w.Name) || strings.Trim(args[0], "0123456789") == "": // or a PID
		return Wrapped{}, false
	case IsInterpreter(w.Name):
		// The script is what matters; "bash -c ..." has none.
		if len(args) < 2 || args[1] == "" || args[1][0] == '-' {
			return Wrapped{}, false
		}
		w.Name += " " + filepath.Base(args[1])
		pattern = append(pattern, regexp.QuoteMeta(args[1]))
	}
	w.Pattern = `(?s)^` + strings.Join(pattern, " ") + `(?: .*)?$`
	return w, true
}

// skip returns patterns for the options that args starts with, and the rest.
func (s syntax) skip(args []string) (pattern, rest []string, ok bool) {
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if arg == "--" {
			return append(pattern, arg), args, true
		}
		if !strings.HasPrefix(arg, "-") {
			return pattern, append([]string{arg}, args...), true
		}
		name, value, attached := splitOption(arg, s)
		values, known := s[name]
		switch {
		case !known || attached && values != 1 || !attached && len(args) < values:
			return nil, nil, false
		case attached:
			pattern = append(pattern, regexp.QuoteMeta(strings.TrimSuffix(arg, value))+anyValue(value))
			continue
		}
		pattern = append(pattern, regexp.QuoteMeta(arg))
		for _, v := range args[:values] {
			pattern = append(pattern, anyValue(v))
		}
		args = args[values:]
	}
	return nil, nil, false
}

// splitOption handles --name=value and -xvalue. Bundled flags such as -qf
// come back as an unknown option.
func splitOption(arg string, s syntax) (name, value string, attached bool) {
	if strings.HasPrefix(arg, "--") {
		return strings.Cut(arg, "=")
	}
	if len(arg) > 2 && s[arg[:2]] == 1 {
		return arg[:2], arg[2:], true
	}
	return arg, "", false
}

// anyValue matches any value with as many spaces as v, so that it cannot
// swallow the arguments after it.
func anyValue(v string) string {
	return strings.Repeat("[^ ]* ", strings.Count(v, " ")) + "[^ ]*"
}
