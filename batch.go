package main

import (
	"crypto"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SignSummary je ishod potpisivanja jednog ili više dokumenata.
type SignSummary struct {
	Path   string       `json:"path"` // sačuvan fajl ili folder, "" ako ništa nije sačuvano
	Done   int          `json:"done"`
	Failed []SignFailed `json:"failed"`
}

type SignFailed struct {
	Name  string `json:"name"`
	Error string `json:"error"`
}

// watchedSigner pamti da li je kartica potpisala, da bi se znalo ko je pogrešio.
type watchedSigner struct {
	crypto.Signer
	signed bool
	err    error
}

func (s *watchedSigner) Sign(r io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	sig, err := s.Signer.Sign(r, digest, opts)
	s.signed, s.err = err == nil, err
	return sig, err
}

// signOne potpisuje jedan dokument. Uz stop nema svrhe nastavljati sa
// sledećim: kartica ili server za vremenski žig ne rade.
func signOne(data []byte, signer crypto.Signer, cert *x509.Certificate, stamp Stamp, tsa TSA) (out []byte, stop bool, err error) {
	w := &watchedSigner{Signer: signer}
	out, err = signPDF(data, w, cert, stamp, tsa, time.Now())
	switch {
	case err == nil:
	case w.err != nil:
		return nil, true, err
	case w.signed && tsa.URL != "":
		return nil, true, fmt.Errorf("Vremenski žig nije dobijen, pa dokument nije sačuvan. Proverite internet i podešavanje žiga, ili ga isključite. (%w)", err)
	default:
		return nil, false, err
	}
	if tsa.URL == "" {
		return out, false, nil
	}
	// Žig vredi samo ako ga je izdao onaj od koga je tražen.
	views, err := checkPDF(out)
	if err != nil || len(views) == 0 {
		return nil, true, errors.New("potpis sa vremenskim žigom nije prošao proveru, pa dokument nije sačuvan")
	}
	if v := views[len(views)-1]; v.Status == "bad" || tsa.URL == defaultTSA && !v.trustedTime {
		return nil, true, errors.New("vremenski žig nije prošao proveru, pa dokument nije sačuvan")
	}
	return out, false, nil
}

// signAll potpisuje dokumente redom i čuva svaki čim je gotov.
func signAll(docs []*openedPDF, stamps []Stamp, tsa TSA, signer crypto.Signer, cert *x509.Certificate, dir string, progress func(int)) SignSummary {
	sum := SignSummary{Failed: []SignFailed{}}
	for i, doc := range docs {
		progress(i + 1)
		out, stop, err := signOne(doc.data, signer, cert, stamps[i], tsa)
		if err == nil {
			err = writeNew(dir, signedName(doc.name), out)
		}
		if err == nil {
			sum.Path = dir
			sum.Done++
			continue
		}
		sum.Failed = append(sum.Failed, SignFailed{doc.name, err.Error()})
		if stop {
			for _, rest := range docs[i+1:] {
				sum.Failed = append(sum.Failed, SignFailed{rest.name, "nije potpisano, jer je potpisivanje prekinuto"})
			}
			break
		}
	}
	return sum
}

func signedName(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name)) + "_potpisano.pdf"
}

// writeNew nikad ne prepisuje postojeći fajl, nego dodaje broj u ime.
func writeNew(dir, name string, data []byte) error {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for n := 1; n < 1000; n++ {
		if n > 1 {
			name = fmt.Sprintf("%s (%d)%s", base, n, ext)
		}
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		if err = errors.Join(err, f.Close()); err != nil {
			os.Remove(path)
		}
		return err
	}
	return errors.New("u folderu već ima previše fajlova sa ovim imenom")
}
