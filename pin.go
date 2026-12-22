package main

import (
	"errors"
	"fmt"

	"github.com/ebfe/scard"
	"github.com/ubavic/bas-celik/v2/card"
)

// PinResult opisuje ishod promene PIN-a. TriesLeft je -1 kad broj nije poznat.
type PinResult struct {
	OK        bool   `json:"ok"`
	TriesLeft int    `json:"triesLeft"`
	Message   string `json:"message"`
}

func pinFailed(tries int, msg string) PinResult { return PinResult{TriesLeft: tries, Message: msg} }

// changePIN šalje stari PIN kartici najviše jednom. Nikad ne pokušava ponovo,
// jer tri pogrešna pokušaja blokiraju karticu.
func changePIN(sc card.Card, oldPIN, newPIN string) PinResult {
	switch {
	case !card.ValidatePin(oldPIN) || !card.ValidatePin(newPIN):
		return pinFailed(-1, "PIN mora da ima od 4 do 8 cifara. Kartici ništa nije poslato.")
	case oldPIN == newPIN:
		return pinFailed(-1, "Novi PIN je isti kao trenutni. Kartici ništa nije poslato.")
	}

	detected, err := card.DetectCardDocument(sc)
	if err != nil {
		return pinFailed(-1, friendlyError(err))
	}
	id, ok := detected.(*card.Gemalto)
	if !ok {
		return pinFailed(-1, "Ova kartica ne podržava promenu PIN-a.")
	}

	tries, err := id.ChangePin(newPIN, oldPIN)
	switch {
	case err == nil:
		return PinResult{OK: true, TriesLeft: -1, Message: "PIN je promenjen."}
	case tries == 0:
		return pinFailed(0, "PIN je blokiran. Podnesite lično zahtev za deblokadu u policijskoj stanici. Tada možete da izaberete i nov PIN.")
	case tries > 0:
		return pinFailed(tries, fmt.Sprintf("Pogrešan trenutni PIN. Preostalo pokušaja: %d. Nemojte da pogađate, PIN je u koverti.", tries))
	default:
		return pinFailed(-1, "PIN nije promenjen: "+err.Error())
	}
}

func changePINInReader(reader, oldPIN, newPIN string) (PinResult, error) {
	ctx, err := scard.EstablishContext()
	if err != nil {
		return PinResult{}, errors.New("servis za kartice ne radi")
	}
	defer ctx.Release()
	sc, err := ctx.Connect(reader, scard.ShareShared, scard.ProtocolAny)
	if err != nil {
		return PinResult{}, errors.New(friendlyError(err))
	}
	defer sc.Disconnect(scard.LeaveCard)
	return changePIN(sc, oldPIN, newPIN), nil
}
