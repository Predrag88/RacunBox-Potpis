package main

import (
	"bytes"
	"crypto"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
)

const (
	maxPDFSize  = 200 << 20
	maxPDFTotal = 500 << 20 // svi izabrani dokumenti su u memoriji
	maxPDFCount = 100
)

// TokenService su funkcije koje koriste sertifikat sa kartice: potpisivanje
// PDF-a i prijava na ePoreze.
type TokenService struct {
	cards *CardService

	mu       sync.Mutex
	docs     []*openedPDF
	smartbox io.Closer
	busy     sync.Mutex
}

// openedPDF je jedan izabrani dokument. Drži se u memoriji da bi se potpisalo tačno
// ono što je prikazano, i ako se fajl u međuvremenu promeni.
type openedPDF struct {
	name string
	data []byte
}

// ServiceShutdown poziva Wails pri gašenju aplikacije.
func (s *TokenService) ServiceShutdown() error {
	s.stopSmartBox()
	return nil
}

// PickPDF bira dokumente i vraća njihova imena, ili prazno za odustajanje.
func (s *TokenService) PickPDF() ([]string, error) {
	paths, err := s.cards.app.Dialog.OpenFile().
		SetTitle("Izaberite jedan ili više PDF-ova").
		AddFilter("PDF dokument", "*.pdf;*.PDF").
		CanChooseFiles(true).
		PromptForMultipleSelection()
	if err != nil || len(paths) == 0 {
		return []string{}, err
	}
	return s.open(paths)
}

// open zamenjuje izabrane dokumente. Ako jedan ne valja, ostaju prethodni.
func (s *TokenService) open(paths []string) ([]string, error) {
	if len(paths) > maxPDFCount {
		return nil, fmt.Errorf("izaberite najviše %d dokumenata odjednom", maxPDFCount)
	}
	var docs []*openedPDF
	total := 0
	for _, path := range paths {
		doc, err := readPDF(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		if total += len(doc.data); total > maxPDFTotal {
			return nil, errors.New("izabrani dokumenti zajedno imaju više od 500 MB")
		}
		docs = append(docs, doc)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.docs = docs
	return names(docs), nil
}

func readPDF(path string) (*openedPDF, error) {
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, errors.New("ovo nije fajl")
	case info.Size() > maxPDFSize:
		return nil, errors.New("PDF je veći od 200 MB")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-")) {
		return nil, errors.New("izabrani fajl nije PDF")
	}
	return &openedPDF{name: filepath.Base(path), data: data}, nil
}

func names(docs []*openedPDF) []string {
	list := make([]string, len(docs))
	for i, d := range docs {
		list[i] = d.name
	}
	return list
}

// RemovePDF izbacuje dokument iz izabranih i vraća preostala imena.
func (s *TokenService) RemovePDF(index int) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if index >= 0 && index < len(s.docs) {
		s.docs = slices.Delete(slices.Clone(s.docs), index, index+1)
	}
	return names(s.docs)
}

func (s *TokenService) current() []*openedPDF {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.docs
}

func (s *TokenService) document(index int) *openedPDF {
	if docs := s.current(); index >= 0 && index < len(docs) {
		return docs[index]
	}
	return nil
}

// dropped otvara PDF-ove prevučene u prozor i javlja strani šta je otvoreno.
func (s *TokenService) dropped(files []string) {
	var result struct {
		Names []string `json:"names"`
		Error string   `json:"error"`
	}
	if len(files) == 0 {
		return
	}
	if list, err := s.open(files); err != nil {
		result.Error = "PDF nije otvoren: " + err.Error()
	} else {
		result.Names = list
	}
	s.cards.app.Event.Emit("dropped", result)
}

// servePDF daje izabrani dokument (?i=redni broj) strani za pregled, a ostalo
// prepušta dalje.
func (s *TokenService) servePDF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/izabrani.pdf" {
			next.ServeHTTP(w, r)
			return
		}
		index, err := strconv.Atoi(r.URL.Query().Get("i"))
		doc := s.document(index)
		if err != nil || doc == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(doc.data)
	})
}

// CheckPDF proverava potpise u jednom od izabranih dokumenata.
func (s *TokenService) CheckPDF(index int) ([]SignatureView, error) {
	doc := s.document(index)
	if doc == nil {
		return nil, errors.New("izaberite PDF")
	}
	return checkPDF(doc.data)
}

// SignPDF potpisuje izabrane dokumente uz jedan unos PIN-a. Za jedan dokument
// posle potpisa pita gde da ga sačuva, a za više njih pre potpisa bira folder.
func (s *TokenService) SignPDF(pin string, stamps []Stamp, tsa TSA) (SignSummary, error) {
	none := SignSummary{Failed: []SignFailed{}}
	if !s.busy.TryLock() {
		return none, errors.New("potpisivanje je već u toku")
	}
	defer s.busy.Unlock()

	docs := s.current()
	if len(docs) == 0 || len(docs) != len(stamps) {
		return none, errors.New("izaberite PDF")
	}
	if err := tsa.validate(); err != nil {
		return none, err
	}
	module, err := installModule()
	if err != nil {
		return none, err
	}

	if len(docs) == 1 {
		var signed []byte
		err = withCardSigner(module, pin, func(signer crypto.Signer, cert *x509.Certificate) error {
			signed, _, err = signOne(docs[0].data, signer, cert, stamps[0], tsa)
			return err
		})
		if err != nil {
			return none, err
		}
		path, err := s.cards.save(signed, signedName(docs[0].name), "PDF dokument")
		if err != nil || path == "" {
			return none, err
		}
		return SignSummary{Path: path, Done: 1, Failed: none.Failed}, nil
	}

	dir, err := s.cards.app.Dialog.OpenFile().
		SetTitle("Izaberite folder za potpisane kopije").
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil || dir == "" {
		return none, err
	}
	sum := none
	err = withCardSigner(module, pin, func(signer crypto.Signer, cert *x509.Certificate) error {
		sum = signAll(docs, stamps, tsa, signer, cert, dir, func(n int) {
			s.cards.app.Event.Emit("signing", map[string]int{"number": n, "total": len(docs)})
		})
		return nil
	})
	if err == nil && sum.Done > 0 {
		s.cards.setSaved(dir)
	}
	return sum, err
}

// Eporezi vraća da li je prijava na ePoreze uključena.
func (s *TokenService) Eporezi() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.smartbox != nil
}

// SetEporezi uključuje ili isključuje zamenu za SmartBox.
func (s *TokenService) SetEporezi(enable bool) (bool, error) {
	if !enable {
		s.stopSmartBox()
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.smartbox != nil {
		return true, nil
	}
	module, err := installModule()
	if err != nil {
		return false, err
	}
	server, err := startSmartBox(module)
	if err != nil {
		return false, err
	}
	s.smartbox = server
	return true, nil
}

func (s *TokenService) stopSmartBox() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.smartbox != nil {
		s.smartbox.Close()
		s.smartbox = nil
	}
	closeTokens() // odjavljuje karticu
}

// OpenEporezi otvara stranicu za prijavu.
func (s *TokenService) OpenEporezi() error {
	if openForEporezi(eporeziURL) {
		return nil
	}
	return s.cards.app.Browser.OpenURL(eporeziURL)
}
