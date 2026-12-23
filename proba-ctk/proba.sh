#!/bin/bash
# Pravi probnu aplikaciju sa dodatkom, potpisanu samo lokalno, i gleda da li je macOS prihvata.
cd "$(dirname "$0")"; rok() { echo "-- $(date +%T) ${*:2:3}"; perl -e 'alarm shift; exec @ARGV' "$@"; echo "   kod $?"; }
 A="/Applications/RB Proba.app"; X="$A/Contents/PlugIns/Token.appex"
sudo rm -rf "$A"; mkdir -p "$A/Contents/MacOS" "$X/Contents/MacOS"
plist() { # fajl, id, izvrsni, tip, dodatno
  echo '<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>'$2'</string><key>CFBundleName</key><string>'$3'</string><key>CFBundleExecutable</key><string>'$3'</string><key>CFBundlePackageType</key><string>'$4'</string><key>CFBundleVersion</key><string>1</string><key>CFBundleShortVersionString</key><string>1.0</string><key>CFBundleInfoDictionaryVersion</key><string>6.0</string><key>CFBundleSupportedPlatforms</key><array><string>MacOSX</string></array><key>LSMinimumSystemVersion</key><string>13.0</string>'"$5"'</dict></plist>' > "$1"; plutil -lint "$1"; }
plist "$A/Contents/Info.plist" rs.racunbox.proba proba APPL
plist "$X/Contents/Info.plist" rs.racunbox.proba.token token 'XPC!' '<key>NSExtension</key><dict><key>NSExtensionPointIdentifier</key><string>com.apple.ctk-tokens</string><key>NSExtensionAttributes</key><dict><key>com.apple.ctk.class-id</key><string>rs.racunbox.proba.token</string><key>com.apple.ctk.driver-class</key><string>ProbaDriver</string><key>com.apple.ctk.token-type</key><string>smartcard</string><key>com.apple.ctk.aid</key><string>A000000063504B43532D3135</string></dict></dict>'
F="-fobjc-arc -mmacosx-version-min=13.0 -arch arm64 -arch x86_64 -framework Foundation -framework CryptoTokenKit"
echo "-- $(date +%T) gradnja"; clang $F app.m -o "$A/Contents/MacOS/proba" && clang $F -fapplication-extension -e _NSExtensionMain token.m -o "$X/Contents/MacOS/token" || exit 1
echo '<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>com.apple.security.app-sandbox</key><true/><key>com.apple.security.smartcard</key><true/></dict></plist>' > /tmp/e.plist
codesign --force --sign - --entitlements /tmp/e.plist "$X"; codesign --force --sign - "$A"; codesign --verify --deep --strict -v "$A"
[ "$1" = preuzeto ] && xattr -w com.apple.quarantine "0083;00000000;Safari;" "$A" # kao da je preuzeto pa odobreno
rok 15 open "$A"; sleep 5; screencapture -x "../r/ekran-${1:-obicno}.png"
echo "== pluginkit"; rok 15 pluginkit -m -v -p com.apple.ctk-tokens
echo "== aplikacija"; rok 20 "$A/Contents/MacOS/proba" 2>&1
echo "== zapisi"; rok 60 log show --last 1m --style compact --predicate 'eventMessage CONTAINS[c] "racunbox.proba" OR eventMessage CONTAINS "RBPROBA"' | grep -v "log show" | cut -c1-300 | tail -40
