//go:build linux && cgo

// Animacija dok se učitava racunbox.rs: kutija se sklopi kao na početku
// aplikacije, a zatim se linije na računu iscrtavaju dok sajt ne stigne.
#include "loader_linux.h"
#include "loader_parts.h"

typedef struct {
	GtkWidget *area;
	GskPath *paths[G_N_ELEMENTS(parts)];
	gint64 start; // 0 dok se ne nacrta prvi kadar
	guint tick;
	gboolean dark;
} Loader;

static double ease(double t) {
	t = CLAMP(t, 0, 1);
	return t * t * (3 - 2 * t);
}

static void draw(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
	Loader *l = data;
	double t = 1e3; // bez animacije je znak odmah ceo
	if (l->tick) {
		gint64 now = gdk_frame_clock_get_frame_time(gtk_widget_get_frame_clock(GTK_WIDGET(area)));
		if (!l->start) l->start = now;
		t = (now - l->start) / (double)G_USEC_PER_SEC;
	}
	double scale = MIN(width, height) / (SIZE + 80); // mesta i za delove koji dolaze sa strane
	cairo_translate(cr, (width - SIZE * scale) / 2, (height - SIZE * scale) / 2);
	cairo_scale(cr, scale, scale);

	for (guint i = 0; i < G_N_ELEMENTS(parts); i++) {
		double p = ease((t - parts[i].delay) / ARRIVE), alpha = p;
		if (parts[i].line && l->tick && t > INTRO) {
			// Linija izbledi, pa se ponovo iscrta s leva na desno.
			double c = t - INTRO;
			c -= (int)(c / CYCLE) * CYCLE + parts[i].delay - .72;
			p = c < .3 ? 1 : ease((c - .3) / ARRIVE);
			alpha = c < .3 ? 1 - ease(c / .3) : p;
		}
		cairo_save(cr);
		if (parts[i].line) {
			graphene_rect_t b;
			gsk_path_get_bounds(l->paths[i], &b);
			cairo_translate(cr, b.origin.x, 0);
			cairo_scale(cr, MAX(p, .001), 1); // nula bi pokvarila cairo
			cairo_translate(cr, -b.origin.x, 0);
		} else {
			cairo_translate(cr, parts[i].x * (1 - p), parts[i].y * (1 - p));
		}
		if (parts[i].accent) cairo_set_source_rgba(cr, .439, .694, .878, alpha); // #70b1e0
		else if (l->dark) cairo_set_source_rgba(cr, .91, .91, .91, alpha);
		else cairo_set_source_rgba(cr, .145, .145, .145, alpha);
		gsk_path_to_cairo(l->paths[i], cr);
		cairo_fill(cr);
		cairo_restore(cr);
	}
}

static gboolean on_tick(GtkWidget *area, GdkFrameClock *clock, gpointer data) {
	gtk_widget_queue_draw(area);
	return G_SOURCE_CONTINUE;
}

static void loader_free(gpointer data) {
	Loader *l = data;
	for (guint i = 0; i < G_N_ELEMENTS(parts); i++) gsk_path_unref(l->paths[i]);
	g_free(l);
}

GtkWidget *loader_new(void) {
	Loader *l = g_new0(Loader, 1);
	for (guint i = 0; i < G_N_ELEMENTS(parts); i++) l->paths[i] = gsk_path_parse(parts[i].path);

	l->area = gtk_drawing_area_new();
	gtk_drawing_area_set_content_width(GTK_DRAWING_AREA(l->area), 130);
	gtk_drawing_area_set_content_height(GTK_DRAWING_AREA(l->area), 130);
	gtk_drawing_area_set_draw_func(GTK_DRAWING_AREA(l->area), draw, l, NULL);

	GtkWidget *middle = gtk_box_new(GTK_ORIENTATION_VERTICAL, 6);
	gtk_widget_set_valign(middle, GTK_ALIGN_CENTER);
	gtk_widget_set_vexpand(middle, TRUE);
	gtk_box_append(GTK_BOX(middle), l->area);
	gtk_box_append(GTK_BOX(middle), gtk_label_new("Učitavanje…"));
	GtkWidget *back = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
	gtk_widget_add_css_class(back, "fakture-loader");
	gtk_box_append(GTK_BOX(back), middle);

	GtkWidget *loader = gtk_revealer_new();
	gtk_revealer_set_transition_type(GTK_REVEALER(loader), GTK_REVEALER_TRANSITION_TYPE_CROSSFADE);
	gtk_revealer_set_child(GTK_REVEALER(loader), back);
	gtk_widget_set_can_target(loader, FALSE);
	g_object_set_data_full(G_OBJECT(loader), "loader", l, loader_free);
	return loader;
}

void loader_show(GtkWidget *loader, gboolean dark) {
	Loader *l = g_object_get_data(G_OBJECT(loader), "loader");
	gboolean animate = TRUE; // sistemsko podešavanje "smanji pokrete"
	g_object_get(gtk_widget_get_settings(loader), "gtk-enable-animations", &animate, NULL);
	l->dark = dark;
	l->start = 0;
	if (animate && !l->tick) l->tick = gtk_widget_add_tick_callback(l->area, on_tick, NULL, NULL);
	gtk_widget_queue_draw(l->area);
	gtk_widget_set_can_target(loader, TRUE); // klik ne sme da prođe do sajta koji se ne vidi
	gtk_revealer_set_transition_duration(GTK_REVEALER(loader), 0);
	gtk_revealer_set_reveal_child(GTK_REVEALER(loader), TRUE);
}

void loader_hide(GtkWidget *loader) {
	Loader *l = g_object_get_data(G_OBJECT(loader), "loader");
	if (l->tick) gtk_widget_remove_tick_callback(l->area, l->tick);
	l->tick = 0;
	gtk_widget_set_can_target(loader, FALSE);
	gtk_revealer_set_transition_duration(GTK_REVEALER(loader), 200);
	gtk_revealer_set_reveal_child(GTK_REVEALER(loader), FALSE);
}

gboolean loader_visible(GtkWidget *loader) {
	return gtk_revealer_get_reveal_child(GTK_REVEALER(loader));
}
