package main

import (
	"bytes"
	"crypto/x509"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/digitorus/pdf"
	"github.com/digitorus/pdfsign/verify"
)

// SignatureView je rezultat provere jednog potpisa.
type SignatureView struct {
	Name   string   `json:"name"`
	Status string   `json:"status"` // ok, warn, bad
	Label  string   `json:"label"`
	Time   string   `json:"time"`
	Issuer string   `json:"issuer"`
	Notes  []string `json:"notes"`

	trustedTime bool // vremenski žig je izdao neko koga sistem prepoznaje
}

// checkPDF proverava sve potpise u dokumentu. Radi bez interneta, pa ne zna da
// li je sertifikat u međuvremenu opozvan.
func checkPDF(data []byte) (views []SignatureView, err error) {
	defer func() { // oštećen PDF ne sme da sruši aplikaciju
		if r := recover(); r != nil {
			views, err = nil, fmt.Errorf("PDF je oštećen ili nije podržan: %v", r)
		}
	}()
	size := int64(len(data))
	rdr, err := pdf.NewReader(bytes.NewReader(data), size)
	if err != nil {
		return nil, fmt.Errorf("PDF ne može da se otvori: %w", err)
	}
	// Lanac sertifikata proverava checkIssuer, zato ga biblioteka ovde preskače.
	opts := verify.DefaultVerifyOptions()
	opts.AllowUntrustedRoots = true
	opts.SkipRevocationCheck = true

	dicts := signatureDicts(rdr)
	last := int64(0)
	for _, d := range dicts {
		if _, end, err := signedRange(d, data); err == nil {
			last = max(last, end)
		}
	}
	views = []SignatureView{}
	for _, d := range dicts {
		signer, err := verify.VerifySignature(d, bytes.NewReader(data), size, opts)
		if err != nil {
			views = append(views, SignatureView{Status: "bad", Label: "Ne može da se proveri", Notes: []string{err.Error()}})
			continue
		}
		views = append(views, signatureView(d, signer, data, last))
	}
	// Biblioteka traži i potpise koje je kasnija izmena uklonila iz dokumenta.
	if _, found := verify.VerifySignatures(rdr, bytes.NewReader(data), size, opts); found > len(dicts) {
		views = append(views, SignatureView{Status: "bad", Label: "Uklonjen potpis",
			Notes: []string{"Dokument je ranije imao još neki potpis, koji je kasnije uklonjen."}})
	}
	return views, nil
}

func signatureView(d pdf.Value, signer *verify.Signer, data []byte, last int64) SignatureView {
	v := SignatureView{Status: "ok", Label: "Ispravan", Notes: []string{}}
	warn := func(text string) {
		if v.Status == "ok" {
			v.Status, v.Label = "warn", "Ispravan, uz napomenu"
		}
		v.Notes = append(v.Notes, text)
	}
	bad := func(text string) {
		v.Status, v.Label = "bad", "Nije ispravan"
		v.Notes = append(v.Notes, text)
	}

	at := time.Now()
	switch {
	case signer.TimeStamp != nil:
		at = signer.TimeStamp.Time
		v.Time = at.Local().Format("02.01.2006. 15:04") + ", vremenski žig"
		name, trusted := tsaName(signer.TimeStamp)
		if name != "" {
			v.Time += " (" + name + ")"
		}
		if v.trustedTime = trusted; !trusted {
			warn("Izdavalac vremenskog žiga nije prepoznat, pa vreme nije nezavisno potvrđeno.")
		}
	case signer.SignatureTime != nil:
		at = *signer.SignatureTime
		v.Time = at.Local().Format("02.01.2006. 15:04") + ", po računaru potpisnika"
	}

	covered, end, rangeErr := signedRange(d, data)
	switch {
	case !signer.ValidSignature:
		bad("Dokument je menjan posle potpisivanja ili je potpis oštećen.")
	case rangeErr != nil || !covered:
		bad("Potpis ne pokriva ceo dokument, pa deo sadržaja može da bude podmetnut.")
	case end < last:
		v.Notes = append(v.Notes, "Posle ovog potpisa dokument je dopunjen i ponovo potpisan. Ovaj potpis važi za raniju verziju.")
	case len(bytes.TrimSpace(data[end:])) > 0:
		warn("Dokument je dopunjen posle poslednjeg potpisa. Dopunu niko nije potpisao.")
	}

	if len(signer.Certificates) == 0 || signer.Certificates[0].Certificate == nil {
		if signer.ValidSignature { // kod oštećenog potpisa sertifikat nije ni čitan
			bad("U potpisu nema sertifikata potpisnika.")
		}
		return v
	}
	cert := signer.Certificates[0].Certificate
	v.Name = signerName(cert)
	if v.Name == "" {
		v.Name = strings.Join(cert.Subject.Organization, ", ")
	}
	v.Issuer = strings.Join(append([]string{cert.Issuer.CommonName}, cert.Issuer.Organization...), ", ")

	var expired x509.CertificateInvalidError
	switch err := checkIssuer(cert, at); {
	case err == nil:
	case errors.As(err, &expired) && expired.Reason == x509.Expired:
		warn("Sertifikat nije važio u trenutku potpisivanja.")
	default:
		warn("Aplikacija prepoznaje samo sertifikate MUP-a sa novijih ličnih karata. Ovaj je izdao neko drugi, pa identitet potpisnika nije potvrđen.")
	}
	return v
}

// checkIssuer proverava da je sertifikat izdao MUP i da je tada važio.
func checkIssuer(cert *x509.Certificate, at time.Time) error {
	ca, err1 := x509.ParseCertificate(mupCitizensCA)
	root, err2 := x509.ParseCertificate(mupRootCA)
	if err := errors.Join(err1, err2); err != nil {
		return err
	}
	roots, between := x509.NewCertPool(), x509.NewCertPool()
	roots.AddCert(root)
	between.AddCert(ca)
	// Dodaci koje Go ne poznaje ne utiču na to ko je izdao sertifikat.
	c := *cert
	c.UnhandledCriticalExtensions = nil
	_, err := c.Verify(x509.VerifyOptions{Roots: roots, Intermediates: between, CurrentTime: at, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
	return err
}

var hexString = regexp.MustCompile(`^\s*<[0-9A-Fa-f\s]*>\s*$`)

// signedRange vraća kraj potpisanog dela i da li je od početka do tog kraja
// potpisano sve osim samog potpisa.
func signedRange(d pdf.Value, data []byte) (covered bool, end int64, err error) {
	r := d.Key("ByteRange")
	if r.Len() != 4 {
		return false, 0, errors.New("neispravan ByteRange")
	}
	start, a, b, n := r.Index(0).Int64(), r.Index(1).Int64(), r.Index(2).Int64(), r.Index(3).Int64()
	size := int64(len(data))
	if start != 0 || a < 0 || b < a || n < 0 || b > size || n > size-b {
		return false, 0, errors.New("neispravan ByteRange")
	}
	return hexString.Match(data[a:b]), b + n, nil
}

// signatureDicts vraća potpise iz polja obrasca, redom kojim su u dokumentu.
func signatureDicts(rdr *pdf.Reader) []pdf.Value {
	var out []pdf.Value
	count := 0
	var walk func(field pdf.Value, inherited string, depth int)
	walk = func(field pdf.Value, inherited string, depth int) {
		if count++; depth > 32 || count > 10000 { // zaštita od kružnih referenci
			return
		}
		if ft := field.Key("FT").Name(); ft != "" {
			inherited = ft
		}
		if v := field.Key("V"); inherited == "Sig" && v.Kind() == pdf.Dict && !v.Key("Contents").IsNull() {
			out = append(out, v)
			return
		}
		for i := range field.Key("Kids").Len() {
			walk(field.Key("Kids").Index(i), inherited, depth+1)
		}
	}
	fields := rdr.Trailer().Key("Root").Key("AcroForm").Key("Fields")
	for i := range fields.Len() {
		walk(fields.Index(i), "", 0)
	}
	return out
}
