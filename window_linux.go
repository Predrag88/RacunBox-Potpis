//go:build linux && cgo

package main

/*
#cgo pkg-config: gtk4
#cgo CFLAGS: -Wno-deprecated-declarations
#include <stdlib.h>
#include <gtk/gtk.h>

// Prozor se crta pre strane, u boji sistemske teme. Bez ovoga tamna aplikacija
// pri pokretanju bljesne belo. Dijalozi zadržavaju izgled sistema.
static void window_background(const char *css) {
	if (!gtk_init_check()) return;
	GtkCssProvider *provider = gtk_css_provider_new();
	gtk_css_provider_load_from_data(provider, css, -1);
	gtk_style_context_add_provider_for_display(gdk_display_get_default(),
		GTK_STYLE_PROVIDER(provider), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
	g_object_unref(provider);
}
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func setWindowBackground(c application.RGBA) {
	css := C.CString(fmt.Sprintf("window:not(.dialog) { background-color: rgb(%d, %d, %d); }", c.Red, c.Green, c.Blue))
	defer C.free(unsafe.Pointer(css))
	C.window_background(css)
}
