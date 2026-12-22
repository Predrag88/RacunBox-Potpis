package main

import _ "embed"

// srb-id-pkcs11 v0.6.0, zvanično izdanje za macOS.
// sha256 8c71d4696fd275582a4b8ba4c4678019cf490ddb10eb83956575228b20551e2e
//
//go:embed module/libsrb-id-pkcs11-darwin-amd64.dylib
var pkcs11Module []byte
