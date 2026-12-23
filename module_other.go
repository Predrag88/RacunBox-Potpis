//go:build !(linux && amd64) && !(darwin && (arm64 || amd64)) && !(windows && amd64)

package main

// Na ostalim sistemima podešavanje browsera još nije podržano.
var pkcs11Module []byte
