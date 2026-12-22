package main

import (
	"errors"
	"runtime"
)

const (
	eporeziURL     = "https://eporezi.purs.gov.rs/user/login.html"
	eupravaURL     = "https://euprava.gov.rs"
	eidRegisterURL = "https://registracijas.eid.gov.rs/sr-Cyrl-RS/kreiranje-naloga-sa-sertifikatom"
)

// PortalResult kaže interfejsu šta je urađeno pre otvaranja eUprave.
type PortalResult struct {
	EporeziOff bool `json:"eporeziOff"` // prijava na ePoreze je bila uključena, pa je isključena
	Configured bool `json:"configured"` // browseri su upravo podešeni
	Clean      bool `json:"clean"`      // otvoren je poseban prozor, bez starih izbora
}

// OpenEuprava otvara prijavu na eUpravu ili registraciju eID naloga. Pre toga
// oslobađa karticu od ePoreza i podešava browser, da korisnik to ne radi sam.
func (s *TokenService) OpenEuprava(register bool) (PortalResult, error) {
	var res PortalResult
	s.cards.mu.Lock()
	kind := s.cards.state.Kind
	s.cards.mu.Unlock()
	switch kind {
	case KindNoReader, KindNoService:
		return res, errors.New("Priključite čitač i ubacite ličnu kartu, pa pokušajte ponovo.")
	case KindNoCard:
		return res, errors.New("Ubacite ličnu kartu u čitač, pa pokušajte ponovo.")
	}
	// Isključivanje ePoreza odjavljuje karticu, pa ne sme usred potpisivanja.
	if !s.busy.TryLock() {
		return res, errors.New("Sačekajte da se potpisivanje završi.")
	}
	defer s.busy.Unlock()

	setup, err := newBrowserSetup()
	if err != nil {
		return res, err
	}
	if res.Configured, err = preparePortal(setup); err != nil {
		return res, err
	}
	if s.Eporezi() {
		s.stopSmartBox()
		res.EporeziOff = true
	}

	url := eupravaURL
	if register {
		url = eidRegisterURL
	}
	if res.Clean = openClean(url); res.Clean {
		return res, nil
	}
	if runtime.GOOS == "darwin" { // drugi browseri na Mac-u ne vide karticu
		return res, errors.New("Firefox nije mogao da se pokrene. Otvorite ga jednom sami, pa pokušajte ponovo.")
	}
	return res, s.cards.app.Browser.OpenURL(url)
}

// ensure podešava browsere samo ako neki nije podešen.
func (b *browserSetup) ensure() (bool, error) {
	st, err := b.status()
	if err != nil || !st.Supported {
		return false, err
	}
	ready := len(st.Browsers) > 0
	for _, br := range st.Browsers {
		ready = ready && br.Enabled
	}
	if ready {
		return false, nil
	}
	return true, b.set(true)
}
