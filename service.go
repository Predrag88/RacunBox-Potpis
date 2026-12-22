package main

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ubavic/bas-celik/v2/document"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const stateEvent = "state"

// CardService su funkcije koje poziva interfejs. Podaci sa kartice stoje samo
// u memoriji i brišu se čim se kartica izvadi.
type CardService struct {
	app   *application.App
	demo  bool
	retry atomic.Bool

	mu    sync.Mutex
	state State
	doc   document.Document
	saved string // poslednji sačuvan fajl

	pinMu sync.Mutex
}

func NewCardService(demo bool) *CardService {
	return &CardService{demo: demo, state: State{Kind: KindNoReader}}
}

// ServiceStartup poziva Wails pri pokretanju aplikacije.
func (s *CardService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if s.demo {
		doc := demoDocument()
		view := newCardView(doc, time.Now())
		view.CanPIN = true // da se vidi prozor; ChangePIN u demo prikazu odbija
		s.setState(State{Kind: KindReady, Reader: "Demo", Demo: true, Card: view}, doc)
		return nil
	}
	go s.watch(ctx)
	return nil
}

func (s *CardService) setState(state State, doc document.Document) {
	s.mu.Lock()
	changed := !reflect.DeepEqual(s.state, state)
	s.state, s.doc = state, doc
	s.mu.Unlock()

	if changed && s.app != nil {
		s.app.Event.Emit(stateEvent, state)
	}
}

// State vraća trenutno stanje (interfejs ga traži pri učitavanju).
func (s *CardService) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Retry ponovo čita ubačenu karticu.
func (s *CardService) Retry() { s.retry.Store(true) }

func (s *CardService) current() (document.Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc == nil {
		return nil, errors.New("kartica više nije u čitaču")
	}
	return s.doc, nil
}

// SavePDF pita gde da sačuva PDF. Vraća putanju, ili "" ako je korisnik odustao.
// Ćirilični natpisi postoje samo za ličnu kartu.
func (s *CardService) SavePDF(cyrillic bool) (string, error) {
	doc, err := s.current()
	if err != nil {
		return "", err
	}
	if id, ok := doc.(*document.IdDocument); ok && cyrillic {
		c := *id
		c.SetCyrillicLabels()
		doc = &c
	}
	data, _, err := doc.BuildPdf()
	if err != nil {
		return "", err
	}
	return s.save(data, fileBase(doc)+".pdf", "PDF dokument")
}

// OpenSaved otvara poslednji sačuvan fajl u podrazumevanom programu.
func (s *CardService) OpenSaved() error {
	s.mu.Lock()
	path := s.saved
	s.mu.Unlock()
	if path == "" {
		return errors.New("nema sačuvanog fajla")
	}
	return s.app.Browser.OpenFile(path)
}

// ChangePIN menja PIN na ubačenoj ličnoj karti.
func (s *CardService) ChangePIN(oldPIN, newPIN string) (PinResult, error) {
	if !s.pinMu.TryLock() {
		return PinResult{}, errors.New("promena PIN-a je već u toku")
	}
	defer s.pinMu.Unlock()
	st := s.State()
	if st.Demo {
		return PinResult{}, errors.New("u demo prikazu nema kartice")
	}
	if st.Kind != KindReady || !st.Card.CanPIN {
		return PinResult{}, errors.New("u čitaču nema lične karte koja podržava promenu PIN-a")
	}
	return changePINInReader(st.Reader, oldPIN, newPIN)
}

// Browsers vraća koji browseri vide karticu.
func (s *CardService) Browsers() (BrowserStatus, error) {
	b, err := newBrowserSetup()
	if err != nil {
		return BrowserStatus{}, err
	}
	return b.status()
}

// SetBrowsers uključuje ili isključuje karticu u browserima.
func (s *CardService) SetBrowsers(enable bool) (BrowserStatus, error) {
	b, err := newBrowserSetup()
	if err != nil {
		return BrowserStatus{}, err
	}
	if err := b.set(enable); err != nil {
		return BrowserStatus{}, err
	}
	return b.status()
}

// SavePhoto čuva fotografiju kao JPEG.
func (s *CardService) SavePhoto() (string, error) {
	doc, err := s.current()
	if err != nil {
		return "", err
	}
	id, ok := doc.(*document.IdDocument)
	if !ok || id.Portrait == nil {
		return "", errors.New("na kartici nema fotografije")
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, id.Portrait, &jpeg.Options{Quality: 95}); err != nil {
		return "", err
	}
	return s.save(buf.Bytes(), fileBase(doc)+".jpg", "JPEG slika")
}

func (s *CardService) save(data []byte, name, filter string) (string, error) {
	ext := filepath.Ext(name)
	path, err := s.app.Dialog.SaveFile().
		SetFilename(name).
		AddFilter(filter, "*"+ext).
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	if err := writePrivate(path, data); err != nil {
		return "", err
	}
	s.setSaved(path)
	return path, nil
}

// setSaved pamti šta otvara dugme "Otvori".
func (s *CardService) setSaved(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved = path
}

// writePrivate piše fajl koji može da čita samo vlasnik naloga.
func writePrivate(path string, data []byte) error {
	return os.WriteFile(path, data, 0o600)
}

func fileBase(doc document.Document) string {
	var name, fallback string
	switch d := doc.(type) {
	case *document.IdDocument:
		name, fallback = d.GivenName+" "+d.Surname, "licna_karta"
	case *document.VehicleDocument:
		name, fallback = "saobracajna "+d.RegistrationNumberOfVehicle, "saobracajna"
	case *document.MedicalDocument:
		name, fallback = "zdravstvena "+d.GivenName+" "+d.FamilyName, "zdravstvena"
	}
	name = strings.Join(strings.Fields(name), "_")
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return -1
		}
		return r
	}, name)
	if name == "" {
		name = fallback
	}
	return name
}
