#!/usr/bin/env bash
# Yoube Jam on a Mac that stays on: no host speaker (-headless), every guest
# listens on their own device and mixes the crossfade there. The Mac's home
# address is what lets yt-dlp download songs (a datacenter address gets 403).
#
#   deploy/mac/setup.sh            build, (re)start now and at every login
#   deploy/mac/setup.sh --dry-run  print what it would write, change nothing
#   deploy/mac/setup.sh --uninstall
#
# Run it from a clone of the repo; run it again after `git pull` to update.
# Public address: see the end of the output (Tailscale Funnel).
set -euo pipefail

LABEL=com.youbejam.server
DATA="${YJ_DATA:-$HOME/Library/Application Support/YoubeJam}"
LOG="${YJ_LOG:-$HOME/Library/Logs/YoubeJam.log}"
PLIST="${YJ_PLIST:-$HOME/Library/LaunchAgents/$LABEL.plist}"
PORT="${YJ_PORT:-8765}"
BIN="$DATA/youbejam"
ENVF="$DATA/env"
DRY=0

case "${1:-}" in
  --dry-run) DRY=1 ;;
  --uninstall)
    launchctl bootout "gui/$(id -u)/$LABEL" 2>/dev/null || true
    rm -f "$PLIST"
    echo "Stopped and removed the login item. Data stays in: $DATA"
    exit 0
    ;;
  "") ;;
  *) echo "usage: $0 [--dry-run|--uninstall]" >&2; exit 2 ;;
esac

cd "$(dirname "$0")/../.."

plist() {
  cat <<PL
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>$LABEL</string>
  <key>ProgramArguments</key>
  <array>
    <string>/bin/bash</string>
    <string>-c</string>
    <string>set -a; . '$ENVF'; exec '$BIN' -headless -behind-proxy -addr 127.0.0.1:$PORT -data '$DATA'</string>
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key><string>/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin</string>
  </dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>ThrottleInterval</key><integer>10</integer>
  <key>StandardOutPath</key><string>$LOG</string>
  <key>StandardErrorPath</key><string>$LOG</string>
</dict>
</plist>
PL
}

if [ "$DRY" = 1 ]; then
  echo "# $PLIST"; plist
  echo "# env file $ENVF is created with a random YOUBEJAM_TOKEN if it does not exist"
  exit 0
fi

command -v brew >/dev/null || { echo "Install Homebrew first: https://brew.sh" >&2; exit 1; }
for pkg in go node yt-dlp ffmpeg; do
  command -v "$pkg" >/dev/null || brew install "$pkg"
done

echo "Building..."
./build.sh >/dev/null
mkdir -p "$DATA" "$(dirname "$LOG")" "$(dirname "$PLIST")"
cp bin/youbejam "$BIN.new" && mv "$BIN.new" "$BIN"

if [ ! -f "$ENVF" ]; then
  umask 077
  {
    echo "# read by the login item; keep it private"
    echo "YOUBEJAM_TOKEN=$(openssl rand -hex 16)"
    echo "# YOUTUBE_API_KEY=       fast search (YouTube Data API v3 key)"
    echo "# YOUBEJAM_ORIGINS=      only when the page is hosted elsewhere, e.g. yoube-jamlive.vercel.app"
    echo "# YOUBEJAM_YT_PROXY=     not needed on a home connection"
  } > "$ENVF"
  echo "Created $ENVF (admin token inside)."
fi
chmod 600 "$ENVF"

plist > "$PLIST"
plutil -lint "$PLIST" >/dev/null
launchctl bootout "gui/$(id -u)/$LABEL" 2>/dev/null || true
launchctl bootstrap "gui/$(id -u)" "$PLIST"
launchctl kickstart -k "gui/$(id -u)/$LABEL"

for _ in $(seq 1 20); do
  curl -fsS "http://127.0.0.1:$PORT/api/info" >/dev/null 2>&1 && ok=1 && break
  sleep 1
done
[ "${ok:-0}" = 1 ] || { echo "The server did not answer. Log: $LOG" >&2; exit 1; }

TOKEN=$(sed -n 's/^YOUBEJAM_TOKEN=//p' "$ENVF")
cat <<DONE

Running on this Mac: http://localhost:$PORT   (log: $LOG)
It starts at every login and restarts if it stops.

1) Keep the Mac awake (needs your password):
     sudo pmset -a sleep 0 disksleep 0 displaysleep 10
   A MacBook also needs power and an open lid, or an external display.

2) Public address that never changes (free, no domain):
   Install Tailscale from https://tailscale.com/download, sign in, turn on
   Funnel for this device (https://login.tailscale.com/admin/dns: HTTPS on;
   the first run of the command below prints the link that allows Funnel), then:
     tailscale funnel --bg $PORT
   It prints https://<this-mac>.<your-tailnet>.ts.net : that is the address for
   everyone. Admin (kick, locks): open it once as  <address>/?token=$TOKEN

3) Fast search: put your YouTube Data API key in $ENVF
   as YOUTUBE_API_KEY=..., then run this script again.
DONE
