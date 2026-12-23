#!/usr/bin/env bash
# Proverava packaging/mac/kartica na simuliranoj kartici. Traži: cc, zlib, openssl.
set -euo pipefail
cd "$(dirname "$0")/.."; w=$(mktemp -d)
openssl req -x509 -newkey rsa:2048 -nodes -keyout "$w/k.pem" -out "$w/c.pem" -days 30 -subj "/C=RS/CN=Proba Auth" -addext "keyUsage=critical,digitalSignature" 2>/dev/null
openssl x509 -in "$w/c.pem" -outform der -out "$w/c.der"
# PSS blok kakav traži TLS 1.3: sistem dopunjava, kartica samo računa
echo poruka > "$w/m"; openssl dgst -sha256 -binary "$w/m" > "$w/h"
openssl pkeyutl -sign -inkey "$w/k.pem" -in "$w/h" -pkeyopt digest:sha256 -pkeyopt rsa_padding_mode:pss -out "$w/pss"
openssl pkeyutl -verifyrecover -certin -inkey "$w/c.pem" -pkeyopt rsa_padding_mode:none -in "$w/pss" -out "$w/blok"
cc -g -Wall -Wextra -Werror -fsanitize=address,undefined packaging/mac/kartica/kartica.c test/kartica/{lazna,test}.c -lz -o "$w/t"
"$w/t" "$w/k.pem" "$w/c.der" "$w/blok" "$w/sig"
cmp /tmp/cert-sa-kartice.der "$w/c.der"
openssl pkeyutl -verify -certin -inkey "$w/c.pem" -in "$w/h" -sigfile "$w/sig" -pkeyopt digest:sha256 -pkeyopt rsa_padding_mode:pss
[ "$(uname)" = Darwin ] || exit 0
clang -g -Wall -fobjc-arc -mmacosx-version-min=13.0 -framework Foundation -framework CryptoTokenKit -framework Security -lz \
  packaging/mac/kartica/kartica.c packaging/mac/kartica/token.m test/kartica/lazna.c test/kartica/mac.m -o "$w/mac"
rm "$w/sig"; "$w/mac" "$w/k.pem" "$w/c.der" "$w/blok" "$w/sig"
openssl pkeyutl -verify -certin -inkey "$w/c.pem" -in "$w/h" -sigfile "$w/sig" -pkeyopt digest:sha256 -pkeyopt rsa_padding_mode:pss
