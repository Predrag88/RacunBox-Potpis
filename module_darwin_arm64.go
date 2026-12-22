package main

import _ "embed"

// srb-id-pkcs11 v0.6.0, zvanično izdanje za macOS.
// sha256 34def9b1c138148e9d27d948baa9aedb34eeaf2e19bc808a0305bd20459eaa09
//
//go:embed module/libsrb-id-pkcs11-darwin-arm64.dylib
var pkcs11Module []byte
