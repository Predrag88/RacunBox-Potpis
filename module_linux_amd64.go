package main

import _ "embed"

// srb-id-pkcs11 v0.6.0, zvanično izdanje (glibc 2.34+).
// sha256 44ae46ddf2975bc1fd901764abd03c56c91108b2f0a4e592938b508fc7ef1e27
//
//go:embed module/libsrb-id-pkcs11-linux-amd64.so
var pkcs11Module []byte
