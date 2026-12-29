#!/bin/sh
# Regenerates the screenshots in docs/ without a graphical session:
# zenity renders through GTK's Broadway backend and headless Chromium
# screenshots it. Needs gtk4-broadwayd (gtk4), zenity, chromium, node,
# imagemagick, a Japanese font. Keep the zenity arguments in sync with
# internal/prompt/prompt.go and internal/i18n/i18n.go.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# libadwaita's default font. It is wide, and zenity stacks buttons that do not
# fit in a row, so a narrower font would hide layout problems.
mkdir -p "$tmp/config/gtk-4.0"
printf '[Settings]\ngtk-font-name=Adwaita Sans 11\n' >"$tmp/config/gtk-4.0/settings.ini"

text='<b>/usr/bin/curl</b> wants to connect to
<b>example.com</b> (93.184.215.14) port 443/tcp

Command: curl https://example.com
User: martin (1000)   PID: 48213'

# shot NAME ARGS... writes docs/NAME.png in the background, each with its own
# display and ports.
n=0
pids=
shot() {
    n=$((n + 1))
    take "$n" "$@" &
    pids="$pids $!"
}

take() {
    i=$1 out=$repo/docs/$2.png
    shift 2
    gtk4-broadwayd ":$((20 + i))" --port "$((8100 + i))" --address 127.0.0.1 >/dev/null 2>&1 &
    bp=$!
    zp=
    trap 'kill $zp $bp 2>/dev/null || true' EXIT
    sleep 1
    G_RESOURCE_OVERLAYS="/org/gnome/Zenity/style.css=$repo/internal/prompt/compact.css" \
        XDG_CONFIG_HOME="$tmp/config" GDK_BACKEND=broadway BROADWAY_DISPLAY=":$((20 + i))" \
        CHARSET=UTF-8 zenity --question \
        --icon=network-wired --timeout=60 "$@" >/dev/null 2>&1 &
    zp=$!
    sleep 2
    node "$here/cdp-shot.mjs" "http://127.0.0.1:$((8100 + i))/" "$tmp/$i.png" "$tmp/profile$i" "$((9330 + i))"
    magick "$tmp/$i.png" -trim -bordercolor white -border 24 -strip "$out"
    echo "wrote $out"
}

shot prompt --title="OpenSnitch" --width=310 --text='<b>/usr/bin/curl</b> to <b>example.com</b> port 443/tcp
<small>curl https://example.com</small>' \
    --ok-label="_Allow once" --cancel-label="_Deny once" --extra-button="_More…"

PANGO_LANGUAGE=ja shot prompt-ja --title="OpenSnitch" --width=390 --text='<b>/usr/bin/curl</b> → <b>example.com</b> ポート 443/tcp
<small>curl https://example.com</small>' \
    --ok-label="今回のみ許可(_A)" --cancel-label="今回のみ拒否(_D)" --extra-button="詳細…(_M)"

shot more --title="OpenSnitch details" --default-cancel --width=590 --text="$text" \
    --ok-label="_Copy details" --cancel-label="_Back" \
    --extra-button="_Pause…" --extra-button="_Deny always" --extra-button="_Allow always"

shot pause --title="OpenSnitch pause" --default-cancel --width=400 --text="<b>Pause OpenSnitch</b> for how long?

Until then, everything is let through without asking, including what your rules deny." \
    --ok-label="_5 minutes" --cancel-label="_Back" \
    --extra-button="_1 hour" --extra-button="_4 hours"

shot scope --title="OpenSnitch rule" --default-cancel --width=480 --text="<b>Allow always</b> for which connections?

$text" \
    --ok-label="Any _program to example.com" --cancel-label="_Back" \
    --extra-button="curl to _any host" --extra-button="curl _to example.com only" \
    --extra-button="This exact _command to any host" \
    --extra-button="This _exact command to example.com only"

shot sandbox --title="OpenSnitch rule" --default-cancel --width=480 --text="<b>Allow always</b> for which connections?

<b>/usr/bin/passt.avx2</b> running <b>claude</b> wants to connect to
<b>docs.python.org</b> (151.101.0.223) port 443/tcp

Command: pasta -q --config-net -- bwrap --args 9 -- claude --resume
User: martin (1000)   PID: 48213" \
    --ok-label="Any _program to docs.python.org" --cancel-label="_Back" \
    --extra-button="claude in pasta to _any host" --extra-button="claude in pasta _to docs.python.org only" \
    --extra-button="This exact _command to any host" \
    --extra-button="This _exact command to docs.python.org only"

failed=0
for p in $pids; do
    wait "$p" || failed=1
done
exit "$failed"
