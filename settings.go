package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Oznaka izvora pokazuje samo da je poseta iz aplikacije, ništa o korisniku.
var fakturePages = map[string]string{
	"pocetna":      "https://racunbox.rs/?izvor=aplikacija",
	"prijava":      "https://racunbox.rs/login.php?izvor=aplikacija",
	"registracija": "https://racunbox.rs/register.php?izvor=aplikacija",
}

// SettingsService pamti temu i otvara deo sa fakturama.
type SettingsService struct {
	app    *application.App
	window *application.WebviewWindow
	path   string
	mu     sync.Mutex
}

type settings struct {
	Theme     string `json:"theme"`
	Timestamp bool   `json:"timestamp"` // žig je uključen
	TSA       TSA    `json:"tsa"`       // bez lozinke; prazan URL je podrazumevani server
}

func newSettingsService() *SettingsService {
	dir, err := os.UserConfigDir()
	if err != nil {
		return &SettingsService{} // bez foldera za podešavanja tema se samo ne pamti
	}
	return &SettingsService{path: filepath.Join(dir, "racunbox-karta", "settings.json")}
}

// theme vraća izabranu temu. Podrazumevana je svetla.
func (s *SettingsService) theme() string {
	if s.load().Theme == "dark" {
		return "dark"
	}
	return "light"
}

func (s *SettingsService) load() (st settings) {
	if data, err := os.ReadFile(s.path); err != nil || json.Unmarshal(data, &st) != nil {
		return settings{}
	}
	return st
}

// change menja podešavanja i ostavlja ostala kakva jesu.
func (s *SettingsService) change(edit func(*settings)) error {
	if s.path == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.load()
	edit(&st)
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	return replaceFile(s.path, data, 0o600)
}

// TimestampView je podešavanje vremenskog žiga za interfejs.
type TimestampView struct {
	On      bool   `json:"on"`
	URL     string `json:"url"` // prazno za podrazumevani server
	User    string `json:"user"`
	Default string `json:"default"`
}

// Timestamp vraća zapamćeno podešavanje vremenskog žiga.
func (s *SettingsService) Timestamp() TimestampView {
	st := s.load()
	return TimestampView{st.Timestamp, st.TSA.URL, st.TSA.User, defaultTSA}
}

// SetTimestamp pamti podešavanje vremenskog žiga. Lozinka se ne čuva.
func (s *SettingsService) SetTimestamp(on bool, url, user string) error {
	return s.change(func(st *settings) { st.Timestamp, st.TSA = on, TSA{URL: url, User: user} })
}

// SetTheme pamti temu za sledeće pokretanje.
func (s *SettingsService) SetTheme(theme string) error {
	if theme != "dark" {
		theme = "light"
	}
	return s.change(func(st *settings) { st.Theme = theme })
}

// LoggedIn vraća da li je korisnik prijavljen na racunbox.rs.
func (s *SettingsService) LoggedIn() bool { return accountPath() != "" }

// OpenSajti otvara sajti.rs u browseru.
func (s *SettingsService) OpenSajti(page string) error {
	url := "https://sajti.rs/"
	if page == "registracija" {
		url += "register.php"
	}
	return s.app.Browser.OpenURL(url)
}

// SiteAction izvršava dugmad iz trake iznad sajta, kad traku crta interfejs.
func (s *SettingsService) SiteAction(action string) { siteAction(action) }

// OpenFakture otvara stranu racunbox.rs u prozoru aplikacije, a gde to nije
// podržano, u browseru. Prazna strana znači nalog prijavljenog korisnika.
func (s *SettingsService) OpenFakture(page, theme string) error {
	url, load := fakturePages[page], true
	if url == "" {
		url, load = fakturePages["pocetna"], false
		if path := accountPath(); path != "" {
			url = "https://racunbox.rs" + path
		}
	}
	err := showFakture(s.window, url, load, theme == "dark", func() { s.app.Event.Emit("home") })
	if errors.Is(err, errors.ErrUnsupported) {
		return s.app.Browser.OpenURL(url)
	}
	return err
}
