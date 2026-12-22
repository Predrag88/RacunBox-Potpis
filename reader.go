package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"runtime"
	"time"

	"github.com/ebfe/scard"
	"github.com/ubavic/bas-celik/v2/card"
	"github.com/ubavic/bas-celik/v2/document"
)

const pollInterval = 700 * time.Millisecond

var errUnsupported = errors.New("kartica nije podržana")

// readDocument čita ličnu kartu, saobraćajnu dozvolu ili zdravstvenu knjižicu. PIN se nigde ne koristi niti šalje.
func readDocument(sc card.Card) (doc document.Document, err error) {
	// Neispravni podaci sa kartice ne smeju da sruše aplikaciju.
	defer func() {
		if r := recover(); r != nil {
			doc, err = nil, fmt.Errorf("neispravni podaci na kartici: %v", r)
		}
	}()

	detected, err := card.DetectCardDocument(sc)
	if errors.Is(err, card.ErrUnknownCard) {
		return nil, errUnsupported
	}
	if err != nil {
		return nil, err
	}

	if err := detected.InitCard(); err != nil {
		return nil, err
	}
	if err := detected.ReadCard(); err != nil {
		return nil, err
	}
	doc, err = detected.GetDocument()
	if err != nil {
		return nil, err
	}

	// gopdf bi JPEG (YCbCr) zapisao kao 16-bitni PNG, koji ne podržava.
	if id, ok := doc.(*document.IdDocument); ok && id.Portrait != nil {
		b := id.Portrait.Bounds()
		rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Bounds(), id.Portrait, b.Min, draw.Src)
		id.Portrait = rgba
	}
	return doc, nil
}

func readFromReader(ctx *scard.Context, reader string) (document.Document, error) {
	sc, err := ctx.Connect(reader, scard.ShareShared, scard.ProtocolAny)
	if err != nil {
		return nil, err
	}
	defer sc.Disconnect(scard.LeaveCard)

	// Transakcija sprečava druge programe da nam usred čitanja promene fajl.
	if err := sc.BeginTransaction(); err != nil {
		return nil, err
	}
	defer sc.EndTransaction(scard.LeaveCard)

	return readDocument(sc)
}

// watch prati čitače dok se aplikacija ne ugasi.
func (s *CardService) watch(ctx context.Context) {
	for ctx.Err() == nil {
		pcsc, err := scard.EstablishContext()
		if err != nil {
			// Windows i macOS gase servis za kartice dok nijedan čitač nije priključen.
			kind := KindNoService
			if runtime.GOOS != "linux" {
				kind = KindNoReader
			}
			s.setState(State{Kind: kind}, nil)
			sleep(ctx, 2*time.Second)
			continue
		}
		s.watchContext(ctx, pcsc)
		pcsc.Release()
		sleep(ctx, pollInterval)
	}
}

// watchContext radi dok je veza sa PC/SC servisom ispravna.
func (s *CardService) watchContext(ctx context.Context, pcsc *scard.Context) {
	lastCard := "" // kartica koju smo već obradili

	for ; ctx.Err() == nil; sleep(ctx, pollInterval) {
		if s.retry.Swap(false) {
			lastCard = ""
		}

		readers, err := pcsc.ListReaders()
		if err != nil && !errors.Is(err, scard.ErrNoReadersAvailable) {
			return // servis je verovatno restartovan; poveži se ponovo
		}
		if len(readers) == 0 {
			lastCard = ""
			s.setState(State{Kind: KindNoReader}, nil)
			continue
		}

		states := make([]scard.ReaderState, len(readers))
		for i, r := range readers {
			states[i] = scard.ReaderState{Reader: r, CurrentState: scard.StateUnaware}
		}
		if err := pcsc.GetStatusChange(states, 0); err != nil && !errors.Is(err, scard.ErrTimeout) {
			if errors.Is(err, scard.ErrUnknownReader) {
				continue // čitač je upravo izvučen
			}
			return
		}

		var present *scard.ReaderState
		for i := range states {
			if states[i].EventState&scard.StatePresent != 0 {
				present = &states[i]
				break
			}
		}
		if present == nil {
			lastCard = ""
			s.setState(State{Kind: KindNoCard, Reader: readers[0]}, nil)
			continue
		}

		// Gornjih 16 bita je brojač ubacivanja, pa se primeti i brza zamena.
		id := fmt.Sprintf("%s|%x|%x", present.Reader, present.Atr, uint32(present.EventState)>>16)
		if id == lastCard {
			continue
		}
		lastCard = id

		if present.EventState&scard.StateMute != 0 {
			s.setState(State{Kind: KindError, Reader: present.Reader, Message: friendlyError(scard.ErrUnresponsiveCard), Help: true}, nil)
			continue
		}

		s.setState(State{Kind: KindReading, Reader: present.Reader}, nil)
		doc, err := readFromReader(pcsc, present.Reader)
		switch {
		case errors.Is(err, errUnsupported):
			s.setState(State{Kind: KindUnsupported, Reader: present.Reader}, nil)
		case err != nil:
			s.setState(State{Kind: KindError, Reader: present.Reader, Message: friendlyError(err), Help: !errors.Is(err, scard.ErrSharingViolation)}, nil)
		default:
			view := newCardView(doc, time.Now())
			view.CanPIN = view.Type == "id" && !card.Atr(present.Atr).Is(card.APOLLO_ATR)
			s.setState(State{Kind: KindReady, Reader: present.Reader, Card: view}, doc)
		}
	}
}

func friendlyError(err error) string {
	switch {
	case errors.Is(err, scard.ErrUnresponsiveCard), errors.Is(err, scard.ErrUnpoweredCard):
		return "Čitač vidi karticu, ali čip ne odgovara. Najčešće je okrenuta naopako."
	case errors.Is(err, scard.ErrSharingViolation):
		return "Karticu trenutno koristi drugi program. Zatvorite ga i pokušajte ponovo."
	case errors.Is(err, scard.ErrRemovedCard), errors.Is(err, scard.ErrNoSmartcard):
		return "Kartica je izvađena pre kraja čitanja."
	}
	return "Čitanje nije uspelo: " + err.Error()
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
