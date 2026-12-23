#!/usr/bin/env bash
# Slike aplikacije na Mac-u bez kartice. Upotreba: mac-slike.sh APLIKACIJA FOLDER
app="$1/Contents/MacOS/racunbox-potpis"; out=$2
shot() { screencapture -x "$out/$1.png"; }
place() { osascript -e 'tell application "System Events" to tell process "racunbox-potpis"
  set frontmost to true
  set position of window 1 to {20, 40}
  set size of window 1 to {1180, 780}
  get {position, size, name} of window 1
end tell'; }
"$app" & pid=$!; sleep 7; place; sleep 1; shot 1-bez-citaca; kill $pid; sleep 1
"$app" --demo & pid=$!; sleep 7; place; sleep 1; shot 2-demo
[ -n "${KLIKOVI:-}" ] && while read -r name x y wait; do cliclick c:$x,$y; sleep "$wait"; shot "$name"; done <<< "$KLIKOVI"
kill -0 $pid && echo "aplikacija radi do kraja"; kill $pid
