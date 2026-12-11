#!/usr/bin/env bash
set -euo pipefail
# The runner gives this command an isolated X server with no reset between clients.
setxkbmap -layout ua
printf 'Xft.dpi: 120\n' | xrdb -nocpp -merge
exec "$1"
