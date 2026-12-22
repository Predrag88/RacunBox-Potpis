//go:build linux && cgo

// Animacija dok se učitava racunbox.rs: kutija se sklopi kao na početku
// aplikacije, a zatim se linije na računu iscrtavaju dok sajt ne stigne.
#include "loader_linux.h"

#define ARRIVE .42 // trajanje dolaska jednog dela, u sekundama
#define INTRO 1.3  // posle ovoga se ponavljaju samo linije
#define CYCLE 1.5
#define SIZE 270.0 // širina i visina znaka u jedinicama iz SVG-a

// Oblici su iz assets/icon.svg, a pomeraji i kašnjenja iz style.css (#splash).
static const struct {
	double delay, x, y;
	gboolean line, accent;
	const char *path;
} parts[] = {
	{0, -36, 18, 0, 0, // leva strana
		"M4.713 98.372 C8.053 98.309 29.137 109.821 33.785 112.066 C52.145 120.935 70.095 130.668 88.331 139.792 "
		"C94.885 143.072 101.373 146.477 107.914 149.779 C110.899 151.286 114.602 152.521 117.13 154.735 C122.465 "
		"159.409 121.395 166.908 121.472 173.265 C121.655 188.515 121.333 203.768 121.466 219.018 C121.562 230.102 "
		"121.347 241.189 121.483 252.271 C121.514 254.807 122.204 262.251 120.25 263.874 C118.176 265.594 109.994 "
		"260.484 107.673 259.256 C95.607 252.874 83.343 246.825 71.148 240.692 C55.759 232.952 40.48 224.985 25.119 "
		"217.191 C17.976 213.567 8.737 210.817 4.013 203.98 C-1.659 195.769 0.355 184.447 0.317 175.008 C0.23 153.424 "
		"0.207 131.835 0.246 110.252 C0.252 106.636 -0.873 98.477 4.713 98.372 Z"},
	{0, 36, 18, 0, 1, // desna strana
		"M244.883 98.595 C246.423 97.513 250.501 96.56 251.312 95.252 C252.599 95.286 253.497 95.714 254.154 96.917 "
		"C254.87 98.231 254.444 100.153 254.57 101.589 C254.634 102.333 255.122 102.912 255.202 103.646 C255.728 "
		"108.441 255.229 113.567 255.229 118.394 L255.229 151.407 C255.229 153.477 255.354 155.591 255.214 157.656 "
		"C255.14 158.75 254.545 159.585 254.642 160.738 C254.705 161.478 255.16 162.086 255.213 162.83 C255.568 167.778 "
		"255.759 177.006 255.199 181.825 C255.123 182.477 254.712 183.011 254.635 183.662 C254.346 186.128 254.657 "
		"188.645 254.18 191.113 C253.914 192.485 252.783 194.423 252.022 195.606 C249.037 200.241 244.965 202.007 "
		"240.347 204.581 C235.706 207.168 231.201 210.031 226.525 212.597 C219.336 216.541 212.51 221.185 205.332 "
		"225.156 C199.607 228.322 194.019 231.624 188.439 235.043 C186.827 236.03 184.962 236.638 183.349 237.628 "
		"C180.01 239.675 176.663 241.631 173.285 243.595 C172.534 244.031 171.942 244.758 171.166 245.146 C168.296 "
		"246.58 145.705 259.242 145.13 260.252 L143.401 260.224 C142.493 256.77 142.91 252.83 142.929 249.282 C142.956 "
		"244.196 142.888 239.111 142.908 234.026 C142.976 216.687 142.97 199.344 142.928 182.005 C142.915 176.499 "
		"141.996 165.158 143.311 160.298 C143.792 158.522 145.239 156.745 146.528 155.472 C148.749 153.277 151.528 "
		"152.452 154.122 150.905 C157.16 149.092 160.139 146.956 163.281 145.332 C165.525 144.173 167.898 143.143 "
		"170.06 141.854 C184.947 132.972 199.968 124.442 215.038 115.906 C217.471 114.529 219.691 112.722 222.133 "
		"111.354 C226.861 108.705 231.533 105.896 236.287 103.334 C239.157 101.788 242.206 100.477 244.883 98.595 Z"},
	{.85, 0, 0, 1, 1, // donja linija
		"M106.67 82.251 C106.537 77.296 111.487 73.009 116.358 73.415 C119.581 73.683 122.885 75.194 126.004 76.024 "
		"C136.798 78.897 147.441 82.347 158.216 85.263 C163.257 86.627 169.871 87.695 169.789 94.333 C169.729 99.171 "
		"164.818 103.177 160.116 102.697 C155.194 102.193 150.162 100.036 145.443 98.615 C136.507 95.923 127.469 93.544 "
		"118.515 90.909 C113.437 89.415 106.849 88.939 106.67 82.251 Z"},
	{.72, 0, 0, 1, 1, // gornja linija
		"M123.216 55.252 C123.305 50.605 128.596 46.166 133.158 46.63 C137.83 47.105 142.587 49.31 147.074 50.642 "
		"C156.888 53.555 166.753 56.38 176.596 59.196 C181.62 60.633 188.497 61.793 188.302 68.485 C188.161 73.353 "
		"183.017 77.475 178.292 76.713 C173.036 75.866 167.754 73.806 162.654 72.298 C153.797 69.681 144.859 67.202 "
		"136.057 64.407 C130.846 62.752 123.079 62.378 123.216 55.252 Z"},
	{.32, 0, 70, 0, 0, // poklopac
		"M128.534 0.037 C134.239 -0.324 139.62 2.008 144.99 3.654 C151.6 5.68 158.196 7.746 164.801 9.789 C189.305 "
		"17.367 214.006 24.323 238.457 32.066 C250.15 35.768 265.913 37.29 269.802 51.249 C270.439 53.536 270.882 "
		"56.842 268.429 58.194 C266.263 59.388 259.819 58.333 257.056 58.583 C251.258 59.108 245.301 62.333 241.016 "
		"66.168 C235.387 71.206 231.597 77.801 227.578 84.097 C226.307 86.088 225.235 88.416 223.667 90.189 C221.551 "
		"92.581 215.794 94.762 212.859 96.366 C206.648 99.763 200.501 103.281 194.32 106.729 C191.881 108.09 189.438 "
		"110.163 186.698 110.784 C187.258 108.32 189.212 106.351 190.568 104.263 C193.377 99.939 196.056 95.532 198.901 "
		"91.226 C207.935 77.553 215.241 62.696 226.927 51.032 C202.938 43.558 178.784 36.62 154.81 29.118 C149.488 "
		"27.452 144.152 25.798 138.79 24.271 C136.542 23.631 134.149 22.591 131.806 22.415 C129.549 22.246 127.061 "
		"22.813 124.971 23.651 C114.525 27.839 109.2 39.657 103.456 48.531 C90.829 68.037 79.154 88.337 65.225 106.964 "
		"L22.873 86.265 C34.203 79.338 46.343 73.666 58.031 67.371 C61.033 65.755 70.407 61.657 72.254 59.615 C74.352 "
		"57.293 75.704 53.738 77.435 51.094 C89.367 32.864 103.507 1.623 128.534 0.037 Z"},
};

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
