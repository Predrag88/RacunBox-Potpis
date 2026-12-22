package main

import (
	"bytes"
	"encoding/base64"
	"image/jpeg"
	"strings"
	"time"

	"github.com/ubavic/bas-celik/v2/document"
)

// Kind opisuje šta aplikacija trenutno prikazuje.
type Kind string

const (
	KindNoService   Kind = "no-service"
	KindNoReader    Kind = "no-reader"
	KindNoCard      Kind = "no-card"
	KindReading     Kind = "reading"
	KindReady       Kind = "ready"
	KindUnsupported Kind = "unsupported"
	KindError       Kind = "error"
)

// State je sve što interfejs treba da zna.
type State struct {
	Kind    Kind      `json:"kind"`
	Reader  string    `json:"reader"`
	Message string    `json:"message"`
	Help    bool      `json:"help"` // prikaži kako se kartica okreće i čisti
	Demo    bool      `json:"demo"`
	Card    *CardView `json:"card"`
}

type Field struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type Section struct {
	Title  string  `json:"title"`
	Fields []Field `json:"fields"`
}

type CardView struct {
	Type     string    `json:"type"` // id, vehicle ili medical
	Name     string    `json:"name"`
	Photo    string    `json:"photo"` // data URL
	Expiry   string    `json:"expiry"`
	Expired  bool      `json:"expired"`
	Sections []Section `json:"sections"`
	CanPIN   bool      `json:"canPin"`
}

func newCardView(d document.Document, now time.Time) *CardView {
	var v *CardView
	switch d := d.(type) {
	case *document.IdDocument:
		v = idView(d)
	case *document.VehicleDocument:
		v = vehicleView(d)
	case *document.MedicalDocument:
		v = medicalView(d)
	default:
		return nil
	}

	// Dokument važi zaključno sa datumom isteka.
	if exp, err := time.ParseInLocation("02.01.2006.", v.Expiry, now.Location()); err == nil {
		v.Expired = !now.Before(exp.AddDate(0, 0, 1))
	}
	return v
}

// add dodaje grupu, bez praznih polja.
func (v *CardView) add(title string, fields ...Field) {
	s := Section{Title: title}
	for _, f := range fields {
		if f.Value = strings.TrimSpace(f.Value); f.Value != "" {
			s.Fields = append(s.Fields, f)
		}
	}
	if len(s.Fields) > 0 {
		v.Sections = append(v.Sections, s)
	}
}

func joinName(parts ...string) string {
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

func idView(d *document.IdDocument) *CardView {
	v := &CardView{Type: "id", Name: joinName(d.GivenName, d.Surname), Expiry: d.ExpiryDate}

	if d.Portrait != nil {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, d.Portrait, &jpeg.Options{Quality: 92}); err == nil {
			v.Photo = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
		}
	}

	v.add("Podaci o građaninu",
		Field{"Prezime", d.Surname},
		Field{"Ime", d.GivenName},
		Field{"Ime jednog roditelja", d.ParentGivenName},
		Field{"JMBG", d.PersonalNumber},
		Field{"Datum rođenja", d.DateOfBirth},
		Field{"Pol", d.Sex},
		Field{"Mesto rođenja", d.GetFullPlaceOfBirth()},
		Field{"Državljanstvo", d.NationalityFull},
		Field{"Status stranca", d.StatusOfForeigner},
		Field{"Osnov boravka", d.PurposeOfStay},
	)
	v.add("Prebivalište",
		Field{"Adresa", d.GetFullAddress(false)},
		Field{"Datum promene adrese", d.AddressDate},
	)
	v.add("Podaci o dokumentu",
		Field{"Broj lične karte", d.DocRegNo},
		Field{"Datum izdavanja", d.IssuingDate},
		Field{"Važi do", d.ExpiryDate},
		Field{"Izdaje", d.IssuingAuthority},
		Field{"Serijski broj", d.DocumentSerialNumber},
	)
	return v
}

func vehicleView(d *document.VehicleDocument) *CardView {
	v := &CardView{Type: "vehicle", Name: d.RegistrationNumberOfVehicle, Expiry: d.ExpiryDate}
	v.add("Vozilo",
		Field{"Registarska oznaka", d.RegistrationNumberOfVehicle},
		Field{"Marka", d.VehicleMake},
		Field{"Tip", d.VehicleType},
		Field{"Model", d.CommercialDescription},
		Field{"Kategorija", d.VehicleCategory},
		Field{"Boja", d.ColourOfVehicle},
		Field{"Godina proizvodnje", d.YearOfProduction},
		Field{"Prva registracija", d.DateOfFirstRegistration},
		Field{"Broj šasije", d.VehicleIdNumber},
		Field{"Broj motora", d.EngineIdNumber},
		Field{"Homologacijska oznaka", d.HomologationMark},
	)
	v.add("Tehnički podaci",
		Field{"Zapremina motora (cm³)", d.EngineCapacity},
		Field{"Snaga motora (kW)", d.MaximumNetPower},
		Field{"Pogonsko gorivo", d.TypeOfFuel},
		Field{"Masa (kg)", d.VehicleMass},
		Field{"Najveća dozvoljena masa (kg)", d.MaximumPermissibleLadenMass},
		Field{"Nosivost (kg)", d.VehicleLoad},
		Field{"Broj osovina", d.NumberOfAxles},
		Field{"Mesta za sedenje", d.NumberOfSeats},
		Field{"Mesta za stajanje", d.NumberOfStandingPlaces},
	)
	v.add("Vlasnik",
		Field{"Ime ili naziv", joinName(d.OwnerName, d.OwnersSurnameOrBusinessName)},
		Field{"JMBG ili matični broj", d.OwnersPersonalNo},
		Field{"Adresa", d.OwnerAddress},
	)
	v.add("Korisnik",
		Field{"Ime ili naziv", joinName(d.UsersName, d.UsersSurnameOrBusinessName)},
		Field{"JMBG ili matični broj", d.UsersPersonalNo},
		Field{"Adresa", d.UsersAddress},
	)
	v.add("Podaci o dokumentu",
		Field{"Izdaje", d.AuthorityIssuing},
		Field{"Datum izdavanja", d.IssuingDate},
		Field{"Važi do", d.ExpiryDate},
		Field{"Serijski broj", d.SerialNumber},
		Field{"Broj saobraćajne dozvole", d.UnambiguousNumber},
	)
	return v
}

func medicalView(d *document.MedicalDocument) *CardView {
	v := &CardView{Type: "medical", Name: joinName(d.GivenName, d.FamilyName), Expiry: d.DateOfExpiry}
	insuredUntil := d.ValidUntil
	if d.PermanentlyValid {
		insuredUntil = "Trajno"
	}
	v.add("Osiguranik",
		Field{"Prezime", d.FamilyName},
		Field{"Ime", d.GivenName},
		Field{"Ime roditelja", d.ParentName},
		Field{"JMBG", d.PersonalNumber},
		Field{"LBO", d.InsurantNumber},
		Field{"Datum rođenja", d.DateOfBirth},
		Field{"Pol", d.Gender},
		Field{"Adresa", d.GetFullStreetAddress()},
		Field{"Mesto", d.GetFullPlaceAddress()},
	)
	v.add("Osiguranje",
		Field{"Overena do, prema kartici", insuredUntil},
		Field{"Nosilac osiguranja", joinName(d.CarrierGivenName, d.CarrierFamilyName)},
		Field{"Srodstvo", d.CarrierRelationship},
		Field{"LBO nosioca", d.CarrierInsurantNumber},
	)
	v.add("Podaci o kartici",
		Field{"Izdaje", d.InsurerName},
		Field{"Broj kartice", d.CardId},
		Field{"Datum izdavanja", d.DateOfIssue},
		Field{"Važi do", d.DateOfExpiry},
	)
	return v
}
