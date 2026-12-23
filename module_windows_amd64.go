package main

import _ "embed"

// srb-id-pkcs11 v0.6.0, zvanično izdanje za Windows. Koristi samo sistemske
// biblioteke, pa ne traži Visual C++ pakete.
// sha256 60e3ff5a34003ac120d3058947c5116c616d0e8b51e94bddf7472152d32cbacc
//
//go:embed module/srb-id-pkcs11-windows-amd64.dll
var pkcs11Module []byte
