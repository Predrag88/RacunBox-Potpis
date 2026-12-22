package main

import (
	"image"
	"image/color"
	"math"

	"github.com/ubavic/bas-celik/v2/document"
)

// demoDocument su potpuno izmišljeni podaci, za probu bez kartice.
func demoDocument() *document.IdDocument {
	return &document.IdDocument{
		Portrait:             demoPortrait(),
		DocumentType:         document.ID_TYPE_ID,
		DocRegNo:             "000000000",
		DocumentSerialNumber: "DEMO0000",
		IssuingDate:          "01.01.2024.",
		ExpiryDate:           "01.01.2034.",
		IssuingAuthority:     "PRIMER",
		PersonalNumber:       "0000000000000",
		Surname:              "Primerović",
		GivenName:            "Primer",
		ParentGivenName:      "Uzorak",
		Sex:                  "-",
		PlaceOfBirth:         "Beograd",
		CommunityOfBirth:     "Vračar",
		StateOfBirth:         "Republika Srbija",
		DateOfBirth:          "01.01.2000.",
		State:                "SRB",
		Community:            "Vračar",
		Place:                "Beograd",
		Street:               "Izmišljena ulica",
		HouseNumber:          "1",
		AddressDate:          "01.01.2024.",
	}
}

func demoPortrait() image.Image {
	const w, h = 240, 320
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg, fg := color.RGBA{226, 238, 247, 255}, color.RGBA{112, 177, 224, 255}
	for y := range h {
		for x := range w {
			head := math.Hypot(float64(x-w/2), float64(y-125)) < 55
			body := math.Hypot(float64(x-w/2)/1.1, float64(y-h)) < 105
			if head || body {
				img.Set(x, y, fg)
			} else {
				img.Set(x, y, bg)
			}
		}
	}
	return img
}
