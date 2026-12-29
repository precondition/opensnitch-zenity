// Package program recognizes programs that act on behalf of others, for which
// a rule on the executable alone would be too broad.
package program

import (
	"path/filepath"
	"regexp"
)

// The daemon reports the resolved executable, so names carry versions
// (python3.14, luajit-2.1.1700000000) and CPU variants (passt.avx2).
var (
	interpreters = regexp.MustCompile(`^(?:` +
		`python|pypy|perl|ruby|php|php-cgi|lua|luajit|tclsh|wish|guile|julia|R|` +
		`node|nodejs|deno|bun|electron|gjs|gjs-console|qjs|` +
		`sh|bash|dash|ash|zsh|fish|ksh|mksh|tcsh|csh|nu|pwsh|busybox|` +
		`java|dotnet|mono|mono-sgen|dart|beam\.smp|` +
		`wine|wine64|wine-preloader|wine64-preloader` +
		`)(?:-?[0-9][0-9.]*[a-z]?)?$`)
	networkHelpers = regexp.MustCompile(`^(?:(?:passt|pasta)(?:\.avx2)?|slirp4netns|rootlessport|docker-proxy)$`)
)

// IsInterpreter reports whether path runs other programs' code, so that a
// rule on the path alone covers every script.
func IsInterpreter(path string) bool {
	return interpreters.MatchString(filepath.Base(path))
}

// IsNetworkHelper reports whether path makes connections on behalf of a
// sandbox or container, so that a rule on the path alone covers all of them.
func IsNetworkHelper(path string) bool {
	return networkHelpers.MatchString(filepath.Base(path))
}
