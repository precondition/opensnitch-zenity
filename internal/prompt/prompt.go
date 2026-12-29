package prompt

import (
	"context"
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vmartinv/opensnitch-zenity/internal/i18n"
	"github.com/vmartinv/opensnitch-zenity/internal/program"
	"github.com/vmartinv/opensnitch-zenity/internal/rules"
	pb "github.com/vmartinv/opensnitch-zenity/proto"
)

var ErrTimeout = errors.New("dialog timed out")

type Choice struct {
	Action   string
	Duration string
	Scope    rules.Scope
}

type Prompter interface {
	Prompt(ctx context.Context, conn *pb.Connection) (Choice, error)
}

// Zenity asks with button dialogs: a small one to allow or deny once, then,
// behind "More…", one with the full details and the "always" answers, and one
// asking what an "always" rule should cover.
type Zenity struct {
	Path    string
	Timeout time.Duration // for all dialogs together
	// Copy puts text on the clipboard; nil means wl-copy or xclip.
	Copy func(ctx context.Context, text string) error
}

// deadlineMargin keeps the last dialog inside the daemon's own deadline,
// leaving time to kill zenity and send the answer.
const deadlineMargin = 3 * time.Second

// Window rules tell the dialogs apart by title: the first one pops up
// uninvited and should not take focus, the others follow a button press.
const titleDecision = "OpenSnitch"

func (z *Zenity) Prompt(ctx context.Context, conn *pb.Connection) (Choice, error) {
	// One budget for all dialogs, so time left after one goes to the next
	// instead of being cut short.
	deadline := time.Now().Add(z.Timeout)
	if d, ok := ctx.Deadline(); ok && d.Add(-deadlineMargin).Before(deadline) {
		deadline = d.Add(-deadlineMargin)
	}
	once := Choice{Duration: rules.DurationOnce, Scope: rules.ScopeProgram}
	if conn.ProcessPath == "" {
		once.Scope = rules.ScopeHost
	}
	for {
		if time.Until(deadline) <= 0 {
			return Choice{}, ErrTimeout
		}
		pressed, err := z.run(ctx, decisionArgs(conn, time.Until(deadline)))
		if err != nil {
			return Choice{}, err
		}
		switch pressed {
		case i18n.T.AllowOnce:
			once.Action = rules.ActionAllow
			return once, nil
		case i18n.T.DenyOnce:
			once.Action = rules.ActionDeny
			return once, nil
		case i18n.T.More:
			c, back, err := z.more(ctx, conn, once, deadline)
			if !back {
				return c, err
			}
		default:
			return Choice{}, fmt.Errorf("unexpected zenity answer %q", pressed)
		}
	}
}

// more shows the full details and the "always" answers until one is chosen.
// back is true when the user returns to the decision dialog.
func (z *Zenity) more(ctx context.Context, conn *pb.Connection, c Choice, deadline time.Time) (_ Choice, back bool, err error) {
	note := ""
	for {
		if time.Until(deadline) <= 0 {
			return Choice{}, false, ErrTimeout
		}
		pressed, err := z.run(ctx, moreArgs(conn, note, time.Until(deadline)))
		if err != nil {
			return Choice{}, false, err
		}
		note = ""
		switch pressed {
		case i18n.T.AllowAlways:
			c.Action = rules.ActionAllow
		case i18n.T.DenyAlways:
			c.Action = rules.ActionDeny
		case i18n.T.Copy:
			note = z.copyDetails(ctx, conn)
			continue
		case i18n.T.Pause:
			c, back, err := z.pause(ctx, deadline)
			if back {
				continue
			}
			return c, false, err
		case i18n.T.Back:
			return Choice{}, true, nil
		default:
			return Choice{}, false, fmt.Errorf("unexpected zenity answer %q", pressed)
		}
		if conn.ProcessPath == "" {
			c.Duration = rules.DurationAlways
			return c, false, nil
		}
		always, back, err := z.scope(ctx, conn, c, deadline)
		if !back {
			return always, false, err
		}
	}
}

type pauseOption struct{ label, duration string }

// pauseOptions are in the order they are shown.
func pauseOptions() [3]pauseOption {
	return [3]pauseOption{
		{i18n.T.Pause5Minutes, "5m"},
		{i18n.T.Pause1Hour, "1h"},
		{i18n.T.Pause4Hours, "4h"},
	}
}

// pause asks how long to let everything through. back is true when the user
// pressed Back.
func (z *Zenity) pause(ctx context.Context, deadline time.Time) (_ Choice, back bool, err error) {
	if time.Until(deadline) <= 0 {
		return Choice{}, false, ErrTimeout
	}
	pressed, err := z.run(ctx, pauseArgs(time.Until(deadline)))
	if err != nil {
		return Choice{}, false, err
	}
	if pressed == i18n.T.Back {
		return Choice{}, true, nil
	}
	for _, p := range pauseOptions() {
		if p.label == pressed {
			return Choice{Action: rules.ActionAllow, Duration: p.duration, Scope: rules.ScopeEverything}, false, nil
		}
	}
	return Choice{}, false, fmt.Errorf("unexpected zenity answer %q", pressed)
}

func pauseArgs(timeout time.Duration) dialog {
	pauses := pauseOptions()
	return defaultCancel(newDialog(titleDecision+" "+i18n.T.TitlePause, i18n.T.PauseText, pauseWidth, timeout, pauses[0].label, i18n.T.Back, pauses[1].label, pauses[2].label))
}

// scope asks what an "always" rule covers. Running out of time still applies
// the chosen action, once. back is true when the user pressed Back.
func (z *Zenity) scope(ctx context.Context, conn *pb.Connection, c Choice, deadline time.Time) (_ Choice, back bool, err error) {
	if time.Until(deadline) <= 0 {
		return c, false, nil
	}
	opts := scopeOptions(conn, c.Action)
	pressed, err := z.run(ctx, scopeArgs(conn, c.Action, opts, time.Until(deadline)))
	if errors.Is(err, ErrTimeout) {
		return c, false, nil
	}
	if err != nil {
		return Choice{}, false, err
	}
	if pressed == i18n.T.Back {
		return Choice{}, true, nil
	}
	for _, o := range opts {
		if o.label == pressed {
			c.Duration, c.Scope = rules.DurationAlways, o.scope
			return c, false, nil
		}
	}
	return Choice{}, false, fmt.Errorf("unexpected zenity answer %q", pressed)
}

// copyDetails returns a note about the result for the re-shown dialog.
func (z *Zenity) copyDetails(ctx context.Context, conn *pb.Connection) string {
	copyText := z.Copy
	if copyText == nil {
		copyText = copyToClipboard
	}
	if err := copyText(ctx, PlainText(conn)); err != nil {
		return "<i>" + html.EscapeString(fmt.Sprintf(i18n.T.CopyFailed, err)) + "</i>"
	}
	return "<i>" + i18n.T.Copied + "</i>"
}

// copyToClipboard uses wl-copy on Wayland, else xclip. Both fork to keep
// serving the clipboard after they return.
func copyToClipboard(ctx context.Context, text string) error {
	name, args := "xclip", []string{"-selection", "clipboard"}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		name, args = "wl-copy", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// run shows a --question dialog and returns the label of the pressed button.
// OK is the first label, Cancel (also window close) the second.
func (z *Zenity) run(ctx context.Context, d dialog) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, d.timeout+2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, z.Path, d.args...)
	cmd.WaitDelay = time.Second
	// Without a UTF-8 locale, zenity would reject labels such as "More…".
	cmd.Env = append(os.Environ(), "CHARSET=UTF-8")
	defer applyStyle(cmd)()
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ErrTimeout
	}
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return d.ok, nil
	case errors.As(err, &exitErr) && exitErr.ExitCode() == 5:
		return "", ErrTimeout
	case errors.As(err, &exitErr) && exitErr.ExitCode() == 1:
		// Extra buttons print their label; Cancel and close print nothing.
		if label := strings.TrimRight(string(out), "\n"); label != "" {
			return label, nil
		}
		return d.cancel, nil
	}
	return "", fmt.Errorf("running zenity: %w", err)
}

type dialog struct {
	args       []string
	ok, cancel string
	timeout    time.Duration
}

func newDialog(title, text string, width int, timeout time.Duration, ok, cancel string, extra ...string) dialog {
	// zenity takes whole seconds and treats 0 as no timeout.
	timeout = max(timeout.Round(time.Second), time.Second)
	args := []string{
		"--question",
		"--title=" + title,
		"--width=" + strconv.Itoa(width),
		"--icon=network-wired",
		"--timeout=" + strconv.Itoa(int(timeout.Seconds())),
		"--text=" + text,
		"--ok-label=" + ok,
		"--cancel-label=" + cancel,
	}
	for _, e := range extra {
		args = append(args, "--extra-button="+e)
	}
	return dialog{args: args, ok: ok, cancel: cancel, timeout: timeout}
}

// defaultCancel makes Enter and Space press Cancel instead of OK.
func defaultCancel(d dialog) dialog {
	d.args = append(d.args, "--default-cancel")
	return d
}

// Closing the window must be the safe answer, so Cancel is "Deny once". Enter
// and Space pick OK, "Allow once", for quick answers from the keyboard.
// Three short buttons fit in one row, which keeps this about as small as a
// notification; zenity stacks buttons that do not fit.
func decisionArgs(conn *pb.Connection, timeout time.Duration) dialog {
	return newDialog(titleDecision, shortText(conn), i18n.T.DecisionWidth, timeout, i18n.T.AllowOnce, i18n.T.DenyOnce, i18n.T.More)
}

// Enter and closing the window go Back; no "always" answer is a default.
func moreArgs(conn *pb.Connection, note string, timeout time.Duration) dialog {
	text := Text(conn)
	if note != "" {
		text += "\n\n" + note
	}
	return defaultCancel(newDialog(titleDecision+" "+i18n.T.TitleDetails, text, max(detailsWidth(conn), i18n.T.DetailsWidth), timeout, i18n.T.Copy, i18n.T.Back, i18n.T.Pause, i18n.T.DenyAlways, i18n.T.AllowAlways))
}

type scopeOption struct {
	scope rules.Scope
	label string
}

// scopeOptions lists what an "always" rule may cover. Allowing an interpreter
// or network helper to any host would allow every script or sandbox, so that
// choice is left out; the exact command line tells them apart.
func scopeOptions(conn *pb.Connection, action string) []scopeOption {
	prog := label(filepath.Base(conn.ProcessPath))
	dest := label(conn.DstHost)
	if dest == "" {
		dest = label(conn.DstIp)
	}
	tooBroad := action == rules.ActionAllow &&
		(program.IsInterpreter(conn.ProcessPath) || program.IsNetworkHelper(conn.ProcessPath))

	// Most specific first; this is the order the user sees.
	var opts []scopeOption
	if rules.Command(conn) != "" {
		opts = append(opts, scopeOption{rules.ScopeCommandHost, fmt.Sprintf(i18n.T.CommandToHost, dest)})
		// Without arguments (a bare "python3") the command identifies nothing.
		if !tooBroad || len(conn.ProcessArgs) > 1 {
			opts = append(opts, scopeOption{rules.ScopeCommand, i18n.T.Command})
		}
	}
	if w, ok := program.FindWrapped(conn.ProcessPath, conn.ProcessArgs); ok {
		// Better than anything about pasta itself, so it takes that place.
		name := fmt.Sprintf(i18n.T.InPasta, label(w.Name))
		opts = append(opts,
			scopeOption{rules.ScopeWrappedHost, fmt.Sprintf(i18n.T.ProgramToHost, name, dest)},
			scopeOption{rules.ScopeWrapped, fmt.Sprintf(i18n.T.Program, name)})
	} else {
		opts = append(opts, scopeOption{rules.ScopeProgramHost, fmt.Sprintf(i18n.T.ProgramToHost, prog, dest)})
		if !tooBroad {
			opts = append(opts, scopeOption{rules.ScopeProgram, fmt.Sprintf(i18n.T.Program, prog)})
		}
	}
	return append(opts, scopeOption{rules.ScopeHost, fmt.Sprintf(i18n.T.AnyProgramToHost, dest)})
}

func scopeArgs(conn *pb.Connection, action string, opts []scopeOption, timeout time.Duration) dialog {
	text := i18n.T.AllowWhich
	if action != rules.ActionAllow {
		text = i18n.T.DenyWhich
	}
	text += "\n\n" + Text(conn)
	// Stacked zenity buttons show the extras reversed, then OK, then Cancel.
	last := len(opts) - 1
	extra := make([]string, 0, last)
	for i := last - 1; i >= 0; i-- {
		extra = append(extra, opts[i].label)
	}
	// Enter must not pick the broadest scope (OK), so it goes Back.
	return defaultCancel(newDialog(titleDecision+" "+i18n.T.TitleRule, text, detailsWidth(conn), timeout, opts[last].label, i18n.T.Back, extra...))
}

const (
	pauseWidth = 400
	// The decision dialog shows at most two lines of the command.
	shortCommand = 80
	// Beyond longCommand runes the other dialogs are widened; beyond maxCommand
	// the middle is hidden so the buttons stay on screen (about 700 px high).
	longCommand = 200
	maxCommand  = 2000
	// Runs without spaces that fit on one line of the decision dialog and of
	// the others.
	shortUnbroken = 35
	maxUnbroken   = 60
)

func detailsWidth(conn *pb.Connection) int {
	if utf8.RuneCountInString(rules.Command(conn)) > longCommand {
		return 900
	}
	return 480
}

// Text renders the connection as Pango markup for the larger dialogs, where
// the command matters because a rule may cover exactly that.
func Text(conn *pb.Connection) string {
	command := rules.Command(conn)
	if head, tail, hidden := cutMiddle(command, maxCommand); hidden > 0 {
		command = fmt.Sprintf(i18n.T.Hidden, head, hidden, tail)
	}
	return details(conn, command, func(s string) string { return breakable(s, maxUnbroken) })
}

// shortText is a summary for the decision dialog. It names the user only when
// that is someone else, such as root or a service account.
func shortText(conn *pb.Connection) string {
	e := func(s string) string { return html.EscapeString(breakable(clean(s), shortUnbroken)) }
	dest := conn.DstHost
	if dest == "" {
		dest = conn.DstIp
	}
	text := fmt.Sprintf(i18n.T.Summary, programText(conn, e), e(dest), conn.DstPort, e(conn.Protocol))
	command := rules.Command(conn)
	if head, tail, hidden := cutMiddle(command, shortCommand); hidden > 0 {
		command = head + " […] " + tail
	}
	if command != "" {
		text += "\n<small>" + e(command) + "</small>"
	}
	if int(conn.UserId) != os.Getuid() {
		text += "\n" + fmt.Sprintf(i18n.T.SummaryUser, e(userName(conn)))
	}
	return text
}

// programText names the program, and what it runs if it is a sandbox helper.
func programText(conn *pb.Connection, e func(string) string) string {
	if conn.ProcessPath == "" {
		return "<b>" + i18n.T.UnknownProcess + "</b>"
	}
	text := "<b>" + e(conn.ProcessPath) + "</b>"
	if w, ok := program.FindWrapped(conn.ProcessPath, conn.ProcessArgs); ok {
		text += fmt.Sprintf(i18n.T.Running, e(w.Name))
	}
	return text
}

func userName(conn *pb.Connection) string {
	id := strconv.FormatUint(uint64(conn.UserId), 10)
	if u, err := user.LookupId(id); err == nil {
		return fmt.Sprintf("%s (%s)", u.Username, id)
	}
	return id
}

// PlainText is Text without markup and with the whole command, for the
// clipboard. details escapes every field, so its only tags are the <b> it
// adds itself.
func PlainText(conn *pb.Connection) string {
	text := details(conn, rules.Command(conn), func(s string) string { return s })
	return html.UnescapeString(strings.NewReplacer("<b>", "", "</b>", "").Replace(text))
}

// details describes the connection as Pango markup; every field is
// attacker-controlled and therefore escaped, after passing through format.
func details(conn *pb.Connection, command string, format func(string) string) string {
	e := func(s string) string { return html.EscapeString(format(clean(s))) }
	dest := "<b>" + e(conn.DstIp) + "</b>"
	if conn.DstHost != "" {
		dest = fmt.Sprintf("<b>%s</b> (%s)", e(conn.DstHost), e(conn.DstIp))
	}
	return fmt.Sprintf(i18n.T.Details,
		programText(conn, e), dest, conn.DstPort, e(conn.Protocol),
		e(command),
		e(userName(conn)), conn.ProcessId)
}

// label prepares s for a button, where a single underscore is a shortcut.
func label(s string) string {
	return strings.ReplaceAll(clean(s), "_", "__")
}

// clean drops control characters, which could fake extra lines in labels.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// cutMiddle splits s into a head and tail of max runes together and reports
// how many runes between them are left out.
func cutMiddle(s string, max int) (head, tail string, hidden int) {
	r := []rune(s)
	hidden = len(r) - max
	if hidden <= 0 {
		return s, "", 0
	}
	n := max - max/4
	return string(r[:n]), string(r[n+hidden:]), hidden
}

// breakable adds zero-width spaces to runs of over max runes without spaces. zenity would
// otherwise stretch the window past the screen edge to fit them on one line.
func breakable(s string, max int) string {
	var b strings.Builder
	run := 0
	for _, r := range s {
		if r == ' ' {
			run = 0
		} else if run++; run > max {
			b.WriteRune('\u200b')
			run = 1
		}
		b.WriteRune(r)
	}
	return b.String()
}
