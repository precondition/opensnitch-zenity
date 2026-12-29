# opensnitch-zenity

[![CI](https://github.com/vmartinv/opensnitch-zenity/actions/workflows/ci.yml/badge.svg)](https://github.com/vmartinv/opensnitch-zenity/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/vmartinv/opensnitch-zenity)](https://github.com/vmartinv/opensnitch-zenity/releases/latest)
[![AUR](https://img.shields.io/aur/version/opensnitch-zenity)](https://aur.archlinux.org/packages/opensnitch-zenity)
[![License: GPL-3.0-or-later](https://img.shields.io/badge/license-GPL--3.0--or--later-blue)](LICENSE)

<p align="center">
  <img src="docs/prompt.png" alt="Small popup: /usr/bin/curl to example.com port 443/tcp, with the buttons Deny once, Allow once and More…" width="390">
</p>

A small prompt UI for the [OpenSnitch](https://github.com/evilsocket/opensnitch)
application firewall daemon. It replaces the Python/Qt `opensnitch-ui` with a
single Go binary that asks about connections using
[zenity](https://gitlab.gnome.org/GNOME/zenity) dialogs.

Unofficial; not affiliated with the OpenSnitch project. Tested against
opensnitchd **1.7.2** on Arch Linux with niri and Hyprland, and zenity 4.2.

## What it does and does not do

- Asks about connections in a popup about the size of a notification, which
  you can answer with the [keyboard](#keyboard).
- Saves rules for a program, a host, an [exact command](#exact-commands), or a
  [program in a pasta sandbox](#programs-in-a-pasta-sandbox).
- [Pauses](#pausing) the firewall for a while.
- Speaks English and [Japanese](#language).
- Does nothing else. There is no statistics view, rule editor or firewall
  editor; edit rules as JSON in `/etc/opensnitchd/rules/` (the daemon reloads
  them on change).
- Idle memory is about 20 MB RSS.

### Compared with opensnitch-ui

| | opensnitch-zenity | opensnitch-ui |
|---|---|---|
| Runtime | one static Go binary + zenity | Python 3 + PyQt + plugins |
| Connection prompts | yes | yes |
| Rule scopes from the prompt | command, program, host, and combinations | many (path, command, user, port, IP, network, ...) |
| Temporary rules | no, only a pause | yes |
| Rule editor, statistics, firewall editor, tray icon | no; edit JSON in `/etc/opensnitchd/rules/` | yes |
| Multiple nodes (remote daemons) | no | yes |
| Good fit for | tiling WMs / Wayland setups that only want the prompt | desktops that want the full GUI |

## The prompt

For each new connection without a rule, the popup above offers:

| Button | Result |
|---|---|
| **Allow once** / **Deny once** | Applies to this connection only. Closing the window = Deny once. |
| **More…** | Opens a second dialog with the full details. |

The first dialog is kept as small as a notification. It shows only the start
and end of a long command, and the user only when it is not you. The other
dialogs show up to 2000 characters of the command, and *Copy details* always
copies all of it.

<p align="center">
  <img src="docs/more.png" alt="Full details of the connection, with the buttons Back, Copy details, Pause…, Deny always and Allow always" width="670">
</p>

| Button | Result |
|---|---|
| **Allow always** / **Deny always** | A third dialog asks what the [rule](#rules) covers. |
| **Pause…** | Lets everything through for a while, see [Pausing](#pausing). |
| **Copy details** | Copies the connection details as plain text (with `wl-copy`, or `xclip` on X11) and shows this dialog again. Ctrl+C does not work in zenity's dialog text; right-click → Copy does, but may add invisible line-break characters to long arguments. |
| **Back** | Returns to the first dialog. |

### Rules

<p align="center">
  <img src="docs/scope.png" alt="Allow always for which connections? This exact command to example.com only, this exact command to any host, curl to example.com only, curl to any host, any program to example.com, Back" width="560">
</p>

The daemon saves the rule to `/etc/opensnitchd/rules/`. Most specific first:

| Choice | Rule matches |
|---|---|
| *This exact command to example.com only* | this program run with exactly these arguments, connecting to this host |
| *This exact command to any host* | this program run with exactly these arguments, any destination |
| *curl to example.com only* | this program connecting to this host |
| *curl to any host* | this program, any destination |
| *Any program to example.com* | any program connecting to this host |

Some choices are left out when they would cover much more than they seem to:

- **Interpreters** (Python, Node, shells, Java, Wine, ...): *Allow always* does
  not offer *python3.14 to any host*, which would allow every Python script.
  Use *This exact command* to allow one script. For an interpreter started
  without arguments, which may be running anything, it is limited to this host.
- **Sandbox and container network helpers** (passt/pasta, slirp4netns,
  rootlessport, docker-proxy): *Allow always* does not offer *passt to any
  host*, which would allow every sandbox.

### Exact commands

*This exact command* compares the whole command line, including upper and lower
case, so other arguments prompt again. It prevents overly broad rules but is not
strong protection: a script can be edited later, a program can fake its command
line, and `python3 sync.py` matches any `sync.py`, whatever directory it is in.

### Programs in a pasta sandbox

<p align="center">
  <img src="docs/sandbox.png" alt="The same dialog for a sandboxed program, with claude in pasta to docs.python.org only and claude in pasta to any host" width="560">
</p>

The daemon sees connections from a sandbox as coming from pasta, whichever
program inside makes them. When pasta's command line shows what it was started
to run, directly or through bwrap, the dialogs name that program and offer
*claude in pasta to example.com only* and *claude in pasta to any host* instead
of the choices about pasta itself.

For `pasta -q -- bwrap --args 9 -- claude --resume`, such a rule matches the
same pasta and bwrap options with any values, then `claude` with any arguments.
It covers everything running inside that sandbox, not just `claude` itself.
Programs inside cannot change pasta's command line, but anyone who can start
pasta on the host can imitate it.

If the command line has an option opensnitch-zenity does not know, or runs
something like `bash -c`, only the other choices are offered.

### Pausing

<p align="center">
  <img src="docs/pause.png" alt="Pause OpenSnitch for how long? Back, 5 minutes, 1 hour, 4 hours" width="480">
</p>

*Pause…* works as if OpenSnitch was not running for 5 minutes, 1 hour or 4
hours: nothing is asked, and everything is let through, including what your
`deny` rules block. The daemon ends the pause itself, even if opensnitch-zenity
has stopped by then.

A notification stays on screen meanwhile, with a *Resume now* button (needs
`notify-send`). `systemctl --user restart opensnitch-zenity` also ends a pause.
Connections opened during a pause stay open afterwards.

### Keyboard

Every button has an Alt shortcut; hold Alt to see the underlined letters.
Japanese buttons show them in parentheses, as in 許可(A).

| Dialog | Shortcuts |
|---|---|
| First | Alt+A allow once, Alt+D deny once, Alt+M more |
| Second | Alt+A allow always, Alt+D deny always, Alt+C copy details, Alt+P pause, Alt+B back |
| Pause | Alt+5 for 5 minutes, Alt+1 for 1 hour, Alt+4 for 4 hours, Alt+B back |
| Scope | Alt+E exact command to this host, Alt+C exact command to any host, Alt+T program (or program in pasta) to this host, Alt+A the same to any host, Alt+P any program to this host, Alt+B back |

In the first dialog, Enter and Space pick *Allow once* and Esc picks *Deny
once*. In the others, all three go *Back*.

If your window manager gives new windows the focus, a key you were typing may
answer the first dialog. A [window rule](#window-rules) can prevent that; then
focus the dialog with a window manager shortcut first, such as
`Mod+Y { focus-floating; }` on niri.

### What happens while a dialog is open

The daemon asks about one connection at a time. **While a dialog is open, every
other connection without a rule is dropped**, unless `default_action` is
`allow`. Most programs try again, and then prompt or succeed. Like the stock
UI, opensnitch-zenity sets this when the daemon connects to it, whatever
`DefaultAction` is in `/etc/opensnitchd/default-config.json`; that setting
applies only when no UI is running, and `allow` there (the usual default) means
nothing is blocked then, except by rules.

An identical connection repeated within 2 s reuses the previous answer instead
of prompting again. *Deny once* also covers the same connection being retried
for 3 minutes.

### When nobody answers

All dialogs share `prompt_timeout` (default and maximum 110 s, just under the
daemon's 120 s limit), so a quick first answer leaves the rest for the others.
If nobody answers the first or second dialog, `default_action` is applied
**once**; if nobody answers the scope dialog, the chosen action is applied
once. Enter in the scope dialog means *Back*, never the broadest scope.

No dialog is shown, and `default_action` is applied once, when:

- neither `WAYLAND_DISPLAY` nor `DISPLAY` is set,
- your graphical session (logind) is not in the foreground or is locked
  (`LockedHint`), or
- `locked_check_command` exits 0 (for lockers that do not set `LockedHint`).

## Install

On Arch Linux, install [from the AUR](https://aur.archlinux.org/packages/opensnitch-zenity):

```sh
yay -S opensnitch-zenity     # or any AUR helper
systemctl --user enable --now opensnitch-zenity.service
sudo systemctl enable --now opensnitchd
```

Or build the same package from a clone:

```sh
sudo pacman -S --needed opensnitch zenity go base-devel
git clone https://github.com/vmartinv/opensnitch-zenity
cd opensnitch-zenity/contrib
makepkg -si
systemctl --user enable --now opensnitch-zenity.service
sudo systemctl enable --now opensnitchd
```

With Nix (flakes):

```sh
nix run github:vmartinv/opensnitch-zenity      # try it
nix profile install github:vmartinv/opensnitch-zenity
```

Elsewhere, download a static binary for x86_64 or arm64 from
[Releases](https://github.com/vmartinv/opensnitch-zenity/releases/latest)
(it needs `zenity` on `PATH`), or run `make build && sudo make install`, which
copies the binary to `/usr/bin` and the unit to `/usr/lib/systemd/user`.

Do not run the stock `opensnitch-ui` at the same time: only one UI can listen
on the socket. opensnitch-zenity refuses to start if another UI is already
listening, but the stock UI silently takes the socket over, and nothing prompts
once you quit it. To edit rules with it, stop opensnitch-zenity first and start
it again afterwards. Both use the same rules.

## Configuration

`~/.config/opensnitch-zenity/config.toml` (all keys optional):

```toml
socket = "unix:///tmp/osui.sock"   # must match Server.Address in default-config.json
prompt_timeout = "110s"            # all dialogs together, 1s..110s
default_action = "deny"            # deny | allow | reject, used when nobody answers;
                                   # allow also lets others through while a dialog is open
notify_on_default = false          # notify-send when default_action is applied
log_level = "info"                 # debug | info | warn | error
zenity_path = "zenity"
locked_check_command = ""          # e.g. "pgrep -x hyprlock"
```

Flags override the file: `--config`, `--socket`, `--timeout`,
`--default-action`, `--log-level`.

Logs go to stderr: `journalctl --user -u opensnitch-zenity -f`.

### Language

<p align="center">
  <img src="docs/prompt-ja.png" alt="The popup in Japanese: 今回のみ拒否(D), 今回のみ許可(A), 詳細…(M)" width="470">
</p>

The dialogs and the pause notification are in English or Japanese, following
`LANGUAGE`, `LC_ALL`, `LC_MESSAGES` and `LANG`. The keyboard shortcuts are the
same in both. For English on a Japanese system, set `LC_MESSAGES=en_US.UTF-8`
(for the service, with `systemctl --user edit opensnitch-zenity` and
`Environment=`).

## Things to know

- **Every user's connections prompt in your session.** opensnitchd is
  system-wide, so other users, root and service accounts (Docker,
  NetworkManager, ...) ask you too; the dialog then shows which user. Use rules
  (below) to decide for them in advance.
- **Give background services rules early.** Without one, systemd-resolved
  (name lookups for every program), time sync or a VPN stop working while a
  dialog is open.
- **Some connections belong to no known program**, for example when the kernel
  itself makes them, as it may for a VPN. They are dropped without a prompt, as
  with the stock UI. Set `"InterceptUnknown": true` in
  `/etc/opensnitchd/default-config.json` to be asked about them.
- **Your own tools prompt too.** Allow your terminal tools, package manager and
  browser early, or the dialogs will keep coming.
- **Socket security.** The socket is created mode 0600 in `/tmp`; the daemon
  runs as root and can still connect. Any local user could create
  `/tmp/osui.sock` first if no UI is running; use a path under
  `/run/user/$UID` in both configs if that matters on your machine.

### Window rules

Zenity dialogs are normal windows. On Hyprland they float and center by default;
otherwise match the window title: `OpenSnitch` for the first dialog,
`OpenSnitch` and one more word, which depends on the language, for the others.
On niri, this puts them in a corner like a notification, and the first one does
not take keyboard focus from what you are typing in:

```kdl
window-rule {
    match title=r#"^OpenSnitch( \S+)?$"#
    open-floating true
    default-floating-position x=16 y=16 relative-to="top-right"
}
window-rule {
    match title="^OpenSnitch$"
    open-focused false
}
```

## Writing rules by hand

The dialog only creates the common rule shapes. Anything else is a JSON file
in `/etc/opensnitchd/rules/`; the daemon picks up changes immediately. A rule
with several conditions uses a `list` operator, and all conditions must match:

```json
{
  "name": "allow-curl-started-by-myapp",
  "enabled": true,
  "precedence": false,
  "action": "allow",
  "duration": "always",
  "operator": {
    "type": "list", "operand": "list", "data": "", "sensitive": false,
    "list": [
      {"type": "simple", "operand": "process.path", "data": "/usr/bin/curl", "sensitive": false},
      {"type": "simple", "operand": "process.parent.path", "data": "/usr/bin/myapp", "sensitive": false}
    ]
  }
}
```

Useful operands: `process.path`, `process.parent.path` (matches any
ancestor), `process.command`, `user.id`, `dest.host`, `dest.ip`,
`dest.network`, `dest.port`, `protocol`. Types: `simple`, `regexp`,
`network`, `list`.

When several rules match, the daemon checks them in name order and a
`deny`/`reject` rule wins over `allow` rules, unless an `allow` rule that
comes first has `"precedence": true`. For example, a `deny` rule on
`user.id` blocks everything that user does, except programs whose `allow`
rules have precedence.

### Temporary rules

Rules that are not "always" exist only in the daemon's memory, with no file.
The stock UI creates them by default ("until restart"). opensnitch-zenity lists
them in its log whenever the daemon connects:

```sh
systemctl --user restart opensnitch-zenity
journalctl --user -u opensnitch-zenity -n 20 | grep 'Temporary rule'
```

To remove them all, restart the daemon: `sudo systemctl restart opensnitchd`.

## Development

```sh
make test     # unit tests + integration tests over a real unix socket
make vet      # gofmt + go vet
contrib/screenshots/shoot.sh   # regenerate the screenshots, headless
make proto    # regenerate proto/*.pb.go after updating proto/ui.proto
```

Texts are in `internal/i18n`. To add a language, copy the English block; the
tests check that nothing is missing and that the shortcuts stay the same.

`proto/ui.proto` is vendored unchanged (apart from `go_package`) from
OpenSnitch v1.7.2. Rule replies mirror what the stock UI sends
(`opensnitch/dialogs/prompt`). For a new daemon version, replace the proto,
run `make proto`, and check the daemon's `daemon/ui/client.go` and
`daemon/rule/rule.go` for changes.

Manual end-to-end check. `--default-action allow` keeps other programs online
while you experiment, but then nothing is really blocked: to test that, leave
it out and check that `curl` prints nothing until you allow it.

```sh
sudo systemctl start opensnitchd
./opensnitch-zenity --log-level debug --default-action allow
curl https://example.org                 # dialog appears; choose More…, Allow always
sudo ls /etc/opensnitchd/rules/          # allow-always-...json saved by the daemon
sudo tail /var/log/opensnitchd.log       # "Saved new rule: ..."
```

## License

GPL-3.0-or-later. See [LICENSE](LICENSE).
