#!/usr/bin/env bash
# Proverava drajver za Windows na simuliranoj kartici, preko Wine-a. Traži:
# mingw sa zlib-om, wine i openssl.
set -euo pipefail
cd "$(dirname "$0")/.."; w=$(mktemp -d); trap 'rm -rf "$w"' EXIT
export WINEDEBUG=-all WINEPREFIX="$w/wine"
openssl req -x509 -newkey rsa:2048 -nodes -keyout "$w/k.pem" -out "$w/c.pem" -days 30 -subj "/C=RS/CN=Proba Auth" -addext "keyUsage=critical,digitalSignature" 2>/dev/null
openssl x509 -in "$w/c.pem" -outform der -out "$w/c.der"
packaging/windows/kartica/napravi.sh
x86_64-w64-mingw32-gcc -static -Wall -Wno-sign-compare -D_WIN32_WINNT=0x0A00 test/kartica/{lazna,windows}.c packaging/mac/kartica/kartica.c -lz -lwinscard -lcrypt32 -lbcrypt -ladvapi32 -o "$w/t.exe"
wine "$w/t.exe" "Z:$w/c.der" "Z:$w"
proveri() { # ime fajla, dužina otiska, opcije za openssl
	head -c "$2" "$w/otisak" > "$w/h"
	openssl pkeyutl -decrypt -inkey "$w/k.pem" -pkeyopt rsa_padding_mode:none -in "$w/$1" -out "$w/sig"
	echo -n "$1: "; openssl pkeyutl -verify -certin -inkey "$w/c.pem" -in "$w/h" -sigfile "$w/sig" "${@:3}"
}
proveri pkcs1 32 -pkeyopt digest:sha256
proveri csp 32 -pkeyopt digest:sha256
proveri pss256 32 -pkeyopt digest:sha256 -pkeyopt rsa_padding_mode:pss -pkeyopt rsa_pss_saltlen:32
proveri pss512 64 -pkeyopt digest:sha512 -pkeyopt rsa_padding_mode:pss -pkeyopt rsa_pss_saltlen:64
# upis u Windows, tuđi drajver za istu karticu i uklanjanje
k='HKLM\SOFTWARE\Microsoft\Cryptography\Calais\SmartCards'
upisano() { wine reg query "$k" /s 2>/dev/null | grep -c 'REG_SZ.*racunbox-kartica.dll' || true; }
dll="Z:$PWD/bin/racunbox-kartica.dll"
wine regsvr32 /s "$dll"; [ "$(upisano)" = 4 ]
wine regsvr32 /s /u "$dll"; [ "$(upisano)" = 0 ]
wine reg add "$k\\Drugi" /v ATR /t REG_BINARY /d 3BF99600008031FE45534345372047434E335E /f >/dev/null
wine reg add "$k\\Drugi" /v "Crypto Provider" /d Drugi /f >/dev/null
wine regsvr32 /s "$dll"; [ "$(upisano)" = 3 ]
wine regsvr32 /s /u "$dll"; [ "$(upisano)" = 0 ]
wine reg query "$k\\Drugi" >/dev/null
echo "upis u Windows: u redu"
