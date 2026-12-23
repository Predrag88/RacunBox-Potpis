//go:build !((linux || darwin || windows) && cgo)

package main

import (
	"crypto"
	"crypto/x509"
	"errors"
	"io"
)

var errNotHere = errors.New("ova mogućnost na ovom sistemu još ne radi")

func installModule() (string, error)          { return "", errNotHere }
func startSmartBox(string) (io.Closer, error) { return nil, errNotHere }
func closeTokens()                            {}

func withCardSigner(string, string, func(crypto.Signer, *x509.Certificate) error) error {
	return errNotHere
}
