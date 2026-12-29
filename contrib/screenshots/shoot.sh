#!/bin/sh
# Regenerates docs/{prompt,more,scope}.png without a graphical session:
# zenity renders through GTK's Broadway backend and headless Chromium
# screenshots it. Needs gtk4-broadwayd (gtk4), zenity, chromium, node,
# imagemagick. Keep the zenity arguments in sync with internal/prompt/prompt.go.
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

shot() {
    out=$1
    shift
    gtk4-broadwayd :5 --port 8085 --address 127.0.0.1 >/dev/null 2>&1 &
    bp=$!
    sleep 1
    G_RESOURCE_OVERLAYS="/org/gnome/Zenity/style.css=$repo/internal/prompt/compact.css" \
        XDG_CONFIG_HOME="$tmp/config" GDK_BACKEND=broadway BROADWAY_DISPLAY=:5 zenity --question \
        --icon=network-wired --timeout=60 "$@" >/dev/null 2>&1 &
    zp=$!
    sleep 2
    node "$here/cdp-shot.mjs" http://127.0.0.1:8085/ "$tmp/raw.png" "$tmp/profile"
    kill "$zp" "$bp" 2>/dev/null || true
    wait 2>/dev/null || true
    magick "$tmp/raw.png" -trim -bordercolor white -border 24 -strip "$out"
    echo "wrote $out"
}

shot "$repo/docs/prompt.png" --title="OpenSnitch" --width=310 --text='<b>/usr/bin/curl</b> to <b>example.com</b> port 443/tcp
<small>curl https://example.com</small>' \
    --ok-label="_Allow once" --cancel-label="_Deny once" --extra-button="_More…"

shot "$repo/docs/more.png" --title="OpenSnitch details" --default-cancel --width=590 --text="$text" \
    --ok-label="_Copy details" --cancel-label="_Back" \
    --extra-button="_Pause…" --extra-button="_Deny always" --extra-button="_Allow always"

shot "$repo/docs/scope.png" --title="OpenSnitch rule" --default-cancel --width=480 --text="<b>Allow always</b> for which connections?

$text" \
    --ok-label="Any _program to example.com" --cancel-label="_Back" \
    --extra-button="curl to _any host" --extra-button="curl _to example.com only" \
    --extra-button="This exact _command to any host" \
    --extra-button="This _exact command to example.com only"
