#!/usr/bin/env bash
# Pravi softversku karticu (SoftHSM) i na njoj proverava potpis PDF-a i ePoreze.
# Traži: softhsm2, opensc, openssl, poppler-utils, xmlsec1.
set -euo pipefail
export SOFTHSM_MODULE=${SOFTHSM_MODULE:-/usr/lib/softhsm/libsofthsm2.so}
work=$(mktemp -d); command -v cygpath >/dev/null && work=$(cygpath -m "$work"); export OUT=${OUT:-$work}
export SOFTHSM2_CONF=$work/conf; mkdir "$work/tokens"
echo "directories.tokendir = $work/tokens" > "$SOFTHSM2_CONF"
softhsm2-util --init-token --free --label test --pin 1234 --so-pin 12345678 >/dev/null
p11() { pkcs11-tool --module "$SOFTHSM_MODULE" --login --pin 1234 "$@" >/dev/null; }
make_cert() { # id, oznaka, keyUsage
  # Ime ide kroz fajl, jer Windows u komandnoj liniji pokvari naša slova.
  printf '%s\n' '[req]' 'distinguished_name=dn' 'x509_extensions=ext' 'prompt=no' 'string_mask=utf8only' '[dn]' 'C=RS' \
    'GN=Đorđe' 'SN=Čolić' "CN=Đorđe Čolić 0101990710020-$2" '[ext]' "keyUsage=critical,$3" > "$work/$1.cnf"
  openssl req -x509 -utf8 -newkey rsa:2048 -nodes -keyout "$work/$1.key" -out "$work/$1.crt" -days 30 \
    -config "$work/$1.cnf" 2>"$work/openssl.txt" || { cat "$work/openssl.txt"; exit 1; }
  openssl pkey -in "$work/$1.key" -outform der -out "$work/$1.kder"
  openssl x509 -in "$work/$1.crt" -outform der -out "$work/$1.cder"
  p11 --write-object "$work/$1.kder" --type privkey --id "$1" --label "$2"
  p11 --write-object "$work/$1.cder" --type cert --id "$1" --label "$2"
}
make_cert 01 AUTH digitalSignature
make_cert 02 SIGN nonRepudiation
go test -count=1 -v -run 'WithToken' .
if command -v pdfsig >/dev/null; then for f in right left none; do echo "== $f"; pdfsig -nocert "$OUT/signed-$f.pdf" | grep -E 'Common Name|Validation|Type|Total|digest'; done; fi
command -v xmlsec1 >/dev/null || exit 0
xmlsec1 --verify --trusted-pem "$work/02.crt" "$OUT/eporezi.xml" 2>&1 | head -3
