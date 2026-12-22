//go:build !(linux && cgo)

package main

import (
	"crypto"
	"crypto/x509"
	"errors"
	"io"
)

var errLinuxOnly = errors.New("ova mogućnost za sada radi samo na Linuxu")

func installModule() (string, error)          { return "", errLinuxOnly }
func startSmartBox(string) (io.Closer, error) { return nil, errLinuxOnly }
func closeTokens()                            {}

func withCardSigner(string, string, func(crypto.Signer, *x509.Certificate) error) error {
	return errLinuxOnly
}
