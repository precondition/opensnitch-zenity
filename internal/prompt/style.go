package prompt

import (
	_ "embed"
	"os"
	"os/exec"

	"golang.org/x/sys/unix"

	"github.com/vmartinv/opensnitch-zenity/internal/log"
)

//go:embed compact.css
var compactCSS []byte

// applyStyle makes cmd, a zenity that has not started, load compact.css in
// place of its own style.css. No zenity option makes its dialogs small. This
// changes no other program, and if a zenity version does not have that file,
// its dialogs only look roomier. Call done once cmd has started or failed.
func applyStyle(cmd *exec.Cmd) (done func()) {
	fd, err := unix.MemfdCreate("compact.css", unix.MFD_CLOEXEC)
	if err != nil {
		log.Debug("No compact style: %s", err)
		return func() {}
	}
	f := os.NewFile(uintptr(fd), "compact.css")
	if _, err := f.Write(compactCSS); err != nil {
		log.Debug("No compact style: %s", err)
		f.Close()
		return func() {}
	}
	cmd.ExtraFiles = []*os.File{f} // becomes descriptor 3
	overlays := "/org/gnome/Zenity/style.css=/proc/self/fd/3"
	if old := os.Getenv("G_RESOURCE_OVERLAYS"); old != "" {
		overlays = old + ":" + overlays
	}
	cmd.Env = append(cmd.Env, "G_RESOURCE_OVERLAYS="+overlays)
	return func() { f.Close() }
}
