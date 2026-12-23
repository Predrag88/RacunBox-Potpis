package main

import "github.com/wailsapp/wails/v3/pkg/application"

// macMenu je meni na vrhu ekrana na Mac-u. Bez stavki Iseci, Kopiraj i Nalepi
// tamo ne rade ni prečice Cmd+X, Cmd+C i Cmd+V.
func macMenu(app *application.App) *application.Menu {
	type item struct {
		role  application.Role
		label string
	}
	menu := app.NewMenu()
	add := func(title string, items ...item) {
		sub := menu.AddSubmenu(title)
		for _, i := range items {
			if i.label == "" {
				sub.AddSeparator()
				continue
			}
			sub.AddRole(i.role)
			if added := sub.FindByRole(i.role); added != nil {
				added.SetLabel(i.label)
			}
		}
	}
	add(appTitle,
		item{application.About, "O programu " + appTitle}, item{},
		item{application.Hide, "Sakrij " + appTitle}, item{application.HideOthers, "Sakrij ostale"}, item{application.UnHide, "Prikaži sve"}, item{},
		item{application.Quit, "Zatvori " + appTitle})
	add("Uredi",
		item{application.Undo, "Opozovi"}, item{application.Redo, "Ponovi"}, item{},
		item{application.Cut, "Iseci"}, item{application.Copy, "Kopiraj"}, item{application.Paste, "Nalepi"}, item{application.SelectAll, "Izaberi sve"})
	add("Prozor", item{application.Minimise, "Umanji"}, item{application.Zoom, "Zumiraj"})
	return menu
}
