#!/usr/bin/env bash
# Pokreće se na Mac-u. Pravi dist/RacunBox-Potpis-VERZIJA.dmg za Apple M i Intel.
# Traži: Go i Xcode Command Line Tools.
set -euo pipefail
cd "$(dirname "$0")"
version=$(cat VERSION)
export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_ENABLED=1
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
app="$work/dmg/RačunBox Potpis.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" dist bin

for arch in arm64 amd64; do
  clang_arch=${arch/amd64/x86_64}
  GOOS=darwin GOARCH=$arch CC="clang -arch $clang_arch" go build -trimpath -tags production -ldflags "-s -w" -o "$work/$arch" .
done
lipo -create -output "$app/Contents/MacOS/racunbox-potpis" "$work/arm64" "$work/amd64"

sed "s/VERZIJA/$version/" packaging/mac/Info.plist > "$app/Contents/Info.plist"
cp LICENSE "$app/Contents/Resources/"; cp -R licenses "$app/Contents/Resources/"
icons="$work/icon.iconset"; mkdir "$icons"
for s in 16 32 128 256 512; do
  sips -z $s $s packaging/mac/icon.png --out "$icons/icon_${s}x$s.png" >/dev/null
  sips -z $((s * 2)) $((s * 2)) packaging/mac/icon.png --out "$icons/icon_${s}x$s@2x.png" >/dev/null
done
iconutil -c icns "$icons" -o "$app/Contents/Resources/icon.icns"

# Bez Apple Developer naloga potpis je samo lokalni ("-").
codesign --force --sign - "$app"
codesign --verify --strict "$app"

ln -s /Applications "$work/dmg/Applications"
hdiutil create -quiet -ov -volname "RačunBox Potpis" -srcfolder "$work/dmg" -format UDZO "dist/RacunBox-Potpis-$version.dmg"
rm -rf "bin/RačunBox Potpis.app"; cp -R "$app" bin/
echo "Gotovo: $PWD/dist/RacunBox-Potpis-$version.dmg"
