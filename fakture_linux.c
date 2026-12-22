//go:build linux && cgo

// racunbox.rs u prozoru aplikacije. Sajt ima svoj WebKit kontekst, svoj proces,
// kolačiće i podešavanja, pa ne može da pozove funkcije aplikacije niti da vidi
// karticu i PIN: ovde ne postoje ni "wails" adrese ni veza ka Go kodu.
#include "fakture_linux.h"
#include "loader_linux.h"
#include <string.h>
#include <webkit/webkit.h>

extern void faktureHome(void);

typedef struct {
	GtkWindow *window;
	WebKitWebView *web;
	GtkWidget *panel; // traka sa dugmadima, sajt i poruka
	GtkWidget *place, *notice, *notice_text, *notice_open;
	GtkWidget *loader; // animacija preko sajta; nema je u prozorima koje otvori sajt
	guint loader_timer;
	char *saved; // URI poslednjeg sačuvanog fajla
} View;

static struct {
	View *main;
	GtkWidget *local; // deo aplikacije za ličnu kartu
	WebKitWebContext *context;
	WebKitNetworkSession *session;
	char *entry_file;
	gboolean keep;            // korisnik nije isključio "Zapamti me"
	gboolean opening_account; // otvara se nalog, a ne prijava ili početna strana
} app;

static View *view_new(GtkWindow *window, WebKitWebView *related);

static gboolean ours(const char *uri) {
	GUri *u = uri ? g_uri_parse(uri, G_URI_FLAGS_NONE, NULL) : NULL;
	if (!u) return FALSE;
	const char *host = g_uri_get_host(u), *scheme = g_uri_get_scheme(u);
	gboolean ok = host && !g_strcmp0(scheme, "https") &&
		(!g_ascii_strcasecmp(host, "racunbox.rs") || g_str_has_suffix(host, ".racunbox.rs"));
	g_uri_unref(u);
	return ok;
}

static void open_outside(View *v, const char *uri) {
	GtkUriLauncher *l = gtk_uri_launcher_new(uri);
	gtk_uri_launcher_launch(l, v->window, NULL, NULL, NULL);
	g_object_unref(l);
}

static void show_notice(View *v, const char *text, const char *saved) {
	g_free(v->saved);
	v->saved = g_strdup(saved);
	gtk_label_set_text(GTK_LABEL(v->notice_text), text);
	gtk_widget_set_visible(v->notice_open, saved != NULL);
	gtk_revealer_set_reveal_child(GTK_REVEALER(v->notice), TRUE);
}

static void on_notice_open(GtkButton *b, View *v) {
	if (!v->saved) return;
	GFile *f = g_file_new_for_uri(v->saved);
	GtkFileLauncher *l = gtk_file_launcher_new(f);
	gtk_file_launcher_launch(l, v->window, NULL, NULL, NULL);
	g_object_unref(l);
	g_object_unref(f);
	gtk_revealer_set_reveal_child(GTK_REVEALER(v->notice), FALSE);
}

static void on_notice_close(GtkButton *b, View *v) {
	gtk_revealer_set_reveal_child(GTK_REVEALER(v->notice), FALSE);
}

// Najduže čekanje na slike i skripte pošto je strana stigla.
#define LOADER_MAX_MS 2500

static void stop_loader_timer(View *v) {
	if (v->loader_timer) g_source_remove(v->loader_timer);
	v->loader_timer = 0;
}

static void hide_loader(View *v) {
	if (!v || !v->loader || !loader_visible(v->loader)) return;
	stop_loader_timer(v);
	loader_hide(v->loader);
}

static gboolean on_loader_timer(gpointer data) {
	View *v = data;
	v->loader_timer = 0;
	hide_loader(v);
	return G_SOURCE_REMOVE;
}

static void on_crash(WebKitWebView *w, WebKitWebProcessTerminationReason reason, View *v) { hide_loader(v); }

static gboolean has_path(const char *path, const char *const *names) {
	for (; *names; names++) if (!strcmp(path, *names)) return TRUE;
	return FALSE;
}

// Zaseban JavaScript svet: sajt ne vidi ni ove skripte ni njihove poruke.
#define WORLD "aplikacija"
#define KEEP_DAYS 30

// PHP šalje kolačić prijave bez roka, pa bi nestao čim se aplikacija zatvori.
// Zato dobija rok, osim ako je korisnik isključio "Zapamti me".
static void on_cookies(GObject *o, GAsyncResult *res, gpointer data) {
	WebKitCookieManager *m = WEBKIT_COOKIE_MANAGER(o);
	GList *list = webkit_cookie_manager_get_cookies_finish(m, res, NULL);
	for (GList *l = list; l; l = l->next) {
		SoupCookie *c = l->data;
		GDateTime *expires = soup_cookie_get_expires(c);
		if (strcmp(soup_cookie_get_name(c), "PHPSESSID")) continue;
		if (expires && g_date_time_to_unix(expires) - g_get_real_time() / G_USEC_PER_SEC > KEEP_DAYS / 2 * 86400) continue;
		soup_cookie_set_max_age(c, KEEP_DAYS * SOUP_COOKIE_MAX_AGE_ONE_DAY);
		webkit_cookie_manager_add_cookie(m, c, NULL, NULL, NULL);
	}
	g_list_free_full(list, (GDestroyNotify)soup_cookie_free);
}

// Dok fajl "pocetna" postoji, aplikacija nudi nalog umesto prijave.
static void on_account(GObject *o, GAsyncResult *res, gpointer data) {
	JSCValue *value = webkit_web_view_evaluate_javascript_finish(WEBKIT_WEB_VIEW(o), res, NULL);
	if (!value) {
		hide_loader(app.main);
		return;
	}
	gboolean redirect = FALSE;
	char *state = jsc_value_to_string(value);
	g_object_unref(value);
	if (!strcmp(state, "in")) {
		g_file_set_contents(app.entry_file, "/index.php", -1, NULL);
		if (app.keep)
			webkit_cookie_manager_get_cookies(webkit_network_session_get_cookie_manager(app.session),
				"https://racunbox.rs/", NULL, on_cookies, NULL);
	} else if (!strcmp(state, "out") || !strcmp(state, "login")) {
		remove(app.entry_file);
		// Prijava je istekla: vodi pravo na prijavu, a ne na početnu stranu sajta.
		redirect = app.opening_account && !strcmp(state, "out");
		if (redirect)
			webkit_web_view_load_uri(WEBKIT_WEB_VIEW(o), "https://racunbox.rs/login.php?izvor=aplikacija");
	}
	app.opening_account = FALSE;
	if (!redirect) hide_loader(app.main);
	g_free(state);
}

// Nalog i početna strana sajta imaju istu adresu, pa se razlikuju po linkovima
// za prijavu i odjavu.
static void check_account(WebKitWebView *w) {
	if (!ours(webkit_web_view_get_uri(w))) return;
	webkit_web_view_evaluate_javascript(w,
		"(() => { const path = location.pathname, has = s => !!document.querySelector(s);"
		"if (path === '/login.php' || path === '/register.php') return 'login';"
		"if (has('a[href*=\"logout\"], form[action*=\"logout\"]')) return 'in';"
		"if (has('a[href*=\"login.php\"]')) return 'out';"
		"return (path === '/' || path === '/index.php') && document.links.length > 3 ? 'in' : ''; })()",
		-1, WORLD, NULL, NULL, on_account, NULL);
}

static void on_remember(WebKitUserContentManager *m, JSCValue *value, gpointer data) {
	app.keep = jsc_value_to_boolean(value);
}

// Traka uvek kaže gde je korisnik, jer prozor nema polje za adresu.
static void update_place(View *v) {
	const char *uri = webkit_web_view_get_uri(v->web);
	char *text = NULL;
	if (uri && !ours(uri) && g_str_has_prefix(uri, "http")) {
		GUri *u = g_uri_parse(uri, G_URI_FLAGS_NONE, NULL);
		if (u) {
			text = g_strdup_printf("Drugi sajt: %s", g_uri_get_host(u));
			g_uri_unref(u);
		}
	}
	gtk_label_set_text(GTK_LABEL(v->place), text ? text : "racunbox.rs");
	g_free(text);
}

static void on_change(GObject *o, GParamSpec *p, View *v) { update_place(v); }
static void on_load_changed(WebKitWebView *w, WebKitLoadEvent e, View *v) {
	update_place(v);
	if (v != app.main) return;
	if (e == WEBKIT_LOAD_STARTED) stop_loader_timer(v);
	if (e == WEBKIT_LOAD_COMMITTED && loader_visible(v->loader)) {
		stop_loader_timer(v);
		v->loader_timer = g_timeout_add(LOADER_MAX_MS, on_loader_timer, v);
	}
	if (e == WEBKIT_LOAD_FINISHED) {
		// Kad se otvara nalog, on_account možda tek vodi na prijavu.
		if (!app.opening_account || !ours(webkit_web_view_get_uri(w))) hide_loader(v);
		check_account(w);
	}
}
static void on_reload(GtkButton *b, View *v) { webkit_web_view_reload(v->web); }

static void on_home(GtkButton *b, View *v) {
	gtk_widget_set_visible(app.main->panel, FALSE);
	gtk_widget_set_visible(app.local, TRUE);
	gtk_widget_grab_focus(app.local);
	faktureHome();
}

// Nazad uvek radi: na prethodnu stranu sajta, a sa prve na početni ekran.
static void on_back(GtkButton *b, View *v) {
	if (webkit_web_view_can_go_back(v->web)) webkit_web_view_go_back(v->web);
	else if (v == app.main) on_home(b, v);
	else gtk_window_destroy(v->window);
}

static gboolean on_policy(WebKitWebView *w, WebKitPolicyDecision *d, WebKitPolicyDecisionType type, View *v) {
	if (type == WEBKIT_POLICY_DECISION_TYPE_RESPONSE) {
		WebKitResponsePolicyDecision *r = WEBKIT_RESPONSE_POLICY_DECISION(d);
		if (webkit_response_policy_decision_is_mime_type_supported(r)) return FALSE;
		webkit_policy_decision_download(d);
		return TRUE;
	}
	WebKitNavigationAction *a = webkit_navigation_policy_decision_get_navigation_action(WEBKIT_NAVIGATION_POLICY_DECISION(d));
	const char *uri = webkit_uri_request_get_uri(webkit_navigation_action_get_request(a));
	const char *scheme = uri ? g_uri_peek_scheme(uri) : NULL;
	gboolean click = webkit_navigation_action_get_navigation_type(a) == WEBKIT_NAVIGATION_TYPE_LINK_CLICKED;
	const char *apps[] = {"mailto", "tel", "sms", "viber", "whatsapp", NULL};
	// Pošta, telefon i linkovi ka drugim sajtovima idu u programe van aplikacije.
	// Preusmeravanja (npr. plaćanje u banci) ostaju u prozoru.
	if (scheme && (g_strv_contains(apps, scheme) || (click && g_str_has_prefix(uri, "http") && !ours(uri)))) {
		if (webkit_navigation_action_is_user_gesture(a)) open_outside(v, uri);
		webkit_policy_decision_ignore(d);
		return TRUE;
	}
	return FALSE;
}

static void on_ready(WebKitWebView *w, View *v) { gtk_window_present(v->window); }
static void on_close(WebKitWebView *w, View *v) { if (v != app.main) gtk_window_destroy(v->window); }

static GtkWidget *on_create(WebKitWebView *w, WebKitNavigationAction *a, View *v) {
	View *n = view_new(NULL, w);
	g_signal_connect(n->web, "ready-to-show", G_CALLBACK(on_ready), n);
	return GTK_WIDGET(n->web);
}

static gboolean on_failed(WebKitWebView *w, WebKitLoadEvent e, const char *uri, GError *err, View *v) {
	if (g_error_matches(err, WEBKIT_NETWORK_ERROR, WEBKIT_NETWORK_ERROR_CANCELLED) || err->domain == WEBKIT_POLICY_ERROR) return TRUE;
	char *link = g_markup_escape_text(uri, -1);
	char *html = g_strdup_printf(
		"<!doctype html><meta charset=utf-8><title>RačunBox</title><meta name=color-scheme content='light dark'>"
		"<style>body{font:14px sans-serif;display:grid;place-content:center;height:90vh;text-align:center}h1{font-size:18px;font-weight:500}</style>"
		"<h1>RačunBox trenutno nije dostupan</h1><p>Proverite internet vezu, pa pokušajte ponovo.<br>Lična karta i potpis rade i bez interneta.</p><p><a href=\"%s\">Pokušaj ponovo</a></p>", link);
	webkit_web_view_load_alternate_html(w, html, uri, NULL);
	g_free(html);
	g_free(link);
	return TRUE;
}

// --- Preuzimanje fajlova, npr. PDF fakture
static View *download_view(WebKitDownload *d) {
	WebKitWebView *w = webkit_download_get_web_view(d);
	View *v = w ? g_object_get_data(G_OBJECT(w), "view") : NULL;
	return v ? v : app.main;
}

static void on_destination(GObject *dialog, GAsyncResult *res, gpointer data) {
	WebKitDownload *d = data;
	GFile *f = gtk_file_dialog_save_finish(GTK_FILE_DIALOG(dialog), res, NULL);
	if (f) {
		char *path = g_file_get_path(f);
		webkit_download_set_allow_overwrite(d, TRUE); // dijalog je već pitao
		if (path) webkit_download_set_destination(d, path);
		else webkit_download_cancel(d);
		g_free(path);
		g_object_unref(f);
	} else {
		webkit_download_cancel(d);
	}
	g_object_unref(d);
}

static gboolean on_decide(WebKitDownload *d, const char *name, gpointer _) {
	View *v = download_view(d);
	GtkFileDialog *dialog = gtk_file_dialog_new();
	gtk_file_dialog_set_title(dialog, "Sačuvaj fajl");
	gtk_file_dialog_set_initial_name(dialog, name && *name ? name : "dokument");
	const char *dir = g_get_user_special_dir(G_USER_DIRECTORY_DOWNLOAD);
	if (dir) {
		GFile *f = g_file_new_for_path(dir);
		gtk_file_dialog_set_initial_folder(dialog, f);
		g_object_unref(f);
	}
	gtk_file_dialog_save(dialog, v ? v->window : NULL, NULL, on_destination, g_object_ref(d));
	g_object_unref(dialog);
	return TRUE;
}

static void on_download_failed(WebKitDownload *d, GError *err, gpointer _) {
	g_object_set_data(G_OBJECT(d), "failed", GINT_TO_POINTER(1));
	View *v = download_view(d);
	if (v && !g_error_matches(err, WEBKIT_DOWNLOAD_ERROR, WEBKIT_DOWNLOAD_ERROR_CANCELLED_BY_USER))
		show_notice(v, "Fajl nije preuzet. Pokušajte ponovo.", NULL);
}

static void on_finished(WebKitDownload *d, gpointer _) {
	View *v = download_view(d);
	const char *path = webkit_download_get_destination(d);
	if (!v || !path || g_object_get_data(G_OBJECT(d), "failed")) return;
	char *base = g_path_get_basename(path), *text = g_strdup_printf("Sačuvano: %s", base);
	char *uri = g_filename_to_uri(path, NULL, NULL);
	show_notice(v, text, uri);
	g_free(uri);
	g_free(text);
	g_free(base);
}

static void on_download(WebKitNetworkSession *s, WebKitDownload *d, gpointer _) {
	g_signal_connect(d, "decide-destination", G_CALLBACK(on_decide), NULL);
	g_signal_connect(d, "failed", G_CALLBACK(on_download_failed), NULL);
	g_signal_connect(d, "finished", G_CALLBACK(on_finished), NULL);
}

// --- Prozor
// Natpisi umesto sistemskih ikonica, jer ih nema svaka tema.
static GtkWidget *text_button(const char *text, GCallback cb, View *v) {
	GtkWidget *b = gtk_button_new_with_label(text);
	g_signal_connect(b, "clicked", cb, v);
	return b;
}

static GtkWidget *row_new(const char *name) {
	GtkWidget *row = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 6);
	gtk_widget_add_css_class(row, name);
	return row;
}

// Prozor se gasi: signali ne smeju da stignu u oslobođenu memoriju.
static void on_destroy(GtkWidget *web, View *v) {
	g_signal_handlers_disconnect_by_data(v->web, v);
	g_object_set_data(G_OBJECT(v->web), "view", NULL);
	if (app.main == v) app.main = NULL;
	stop_loader_timer(v);
	g_free(v->saved);
	g_free(v);
}

// Bez "related" pravi deo za sajt u datom prozoru. Sa "related" pravi poseban
// prozor koji je otvorio sajt, npr. za pregled fakture.
static View *view_new(GtkWindow *window, WebKitWebView *related) {
	View *v = g_new0(View, 1);
	v->window = window;
	if (related) {
		v->web = g_object_new(WEBKIT_TYPE_WEB_VIEW, "related-view", related, NULL);
	} else {
		WebKitUserContentManager *content = webkit_user_content_manager_new();
		// "Zapamti me" je unapred štiklirano; korisnik može da ga isključi.
		const char *allow[] = {"https://racunbox.rs/login.php*", NULL};
		WebKitUserScript *script = webkit_user_script_new_for_world(
			"{ const box = document.querySelector('input[type=checkbox][name=remember]'); if (box) {"
			"const tell = () => window.webkit.messageHandlers.zapamti.postMessage(box.checked);"
			"box.checked = true; tell(); box.addEventListener('change', tell); } }",
			WEBKIT_USER_CONTENT_INJECT_TOP_FRAME, WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_END, WORLD, allow, NULL);
		g_signal_connect(content, "script-message-received::zapamti", G_CALLBACK(on_remember), NULL);
		webkit_user_content_manager_register_script_message_handler(content, "zapamti", WORLD);
		webkit_user_content_manager_add_script(content, script);
		webkit_user_script_unref(script);
		v->web = g_object_new(WEBKIT_TYPE_WEB_VIEW, "web-context", app.context,
			"network-session", app.session, "user-content-manager", content, NULL);
		g_object_unref(content);
	}
	g_object_set_data(G_OBJECT(v->web), "view", v);
	gtk_widget_set_vexpand(GTK_WIDGET(v->web), TRUE);

	GtkWidget *bar = row_new("fakture-bar");
	gtk_box_append(GTK_BOX(bar), text_button("←  Nazad", G_CALLBACK(on_back), v));
	if (!related) gtk_box_append(GTK_BOX(bar), text_button("Početni ekran", G_CALLBACK(on_home), v));
	gtk_box_append(GTK_BOX(bar), text_button("Osveži", G_CALLBACK(on_reload), v));
	v->place = gtk_label_new("racunbox.rs");
	gtk_label_set_ellipsize(GTK_LABEL(v->place), PANGO_ELLIPSIZE_END);
	gtk_label_set_xalign(GTK_LABEL(v->place), 0);
	gtk_widget_set_hexpand(v->place, TRUE);
	gtk_box_append(GTK_BOX(bar), v->place);

	GtkWidget *row = row_new("fakture-bar");
	v->notice_text = gtk_label_new("");
	gtk_label_set_ellipsize(GTK_LABEL(v->notice_text), PANGO_ELLIPSIZE_MIDDLE);
	gtk_label_set_xalign(GTK_LABEL(v->notice_text), 0);
	gtk_widget_set_hexpand(v->notice_text, TRUE);
	v->notice_open = gtk_button_new_with_label("Otvori");
	g_signal_connect(v->notice_open, "clicked", G_CALLBACK(on_notice_open), v);
	gtk_box_append(GTK_BOX(row), v->notice_text);
	gtk_box_append(GTK_BOX(row), v->notice_open);
	gtk_box_append(GTK_BOX(row), text_button("Zatvori", G_CALLBACK(on_notice_close), v));
	v->notice = gtk_revealer_new();
	gtk_revealer_set_child(GTK_REVEALER(v->notice), row);

	v->panel = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
	gtk_box_append(GTK_BOX(v->panel), bar);
	if (related) {
		gtk_box_append(GTK_BOX(v->panel), GTK_WIDGET(v->web));
	} else {
		GtkWidget *overlay = gtk_overlay_new();
		v->loader = loader_new();
		gtk_overlay_set_child(GTK_OVERLAY(overlay), GTK_WIDGET(v->web));
		gtk_overlay_add_overlay(GTK_OVERLAY(overlay), v->loader);
		gtk_box_append(GTK_BOX(v->panel), overlay);
	}
	gtk_box_append(GTK_BOX(v->panel), v->notice);
	if (related) {
		v->window = GTK_WINDOW(gtk_window_new());
		gtk_window_set_title(v->window, "RačunBox");
		gtk_window_set_default_size(v->window, 1000, 780);
		gtk_window_set_child(v->window, v->panel);
	}

	g_signal_connect(v->web, "notify::uri", G_CALLBACK(on_change), v);
	g_signal_connect(v->web, "load-changed", G_CALLBACK(on_load_changed), v);
	g_signal_connect(v->web, "decide-policy", G_CALLBACK(on_policy), v);
	g_signal_connect(v->web, "create", G_CALLBACK(on_create), v);
	g_signal_connect(v->web, "close", G_CALLBACK(on_close), v);
	g_signal_connect(v->web, "load-failed", G_CALLBACK(on_failed), v);
	g_signal_connect(v->web, "web-process-terminated", G_CALLBACK(on_crash), v);
	g_signal_connect(v->web, "destroy", G_CALLBACK(on_destroy), v);
	update_place(v);
	return v;
}

static void set_style(gboolean dark) {
	static GtkCssProvider *provider;
	if (!provider) {
		provider = gtk_css_provider_new();
		gtk_style_context_add_provider_for_display(gdk_display_get_default(),
			GTK_STYLE_PROVIDER(provider), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
	}
	// Boje iz tokens.css: bg, text, border, mist, mist-hover.
	const char *c[2][5] = {{"#f5f5f5", "#252525", "#e4e4e4", "#e9e9e9", "#e0e0e0"}, {"#141414", "#e8e8e8", "#2a2a2a", "#262626", "#2f2f2f"}};
	const char **t = c[dark ? 1 : 0];
	char *css = g_strdup_printf(
		".fakture-bar { background: %s; color: %s; padding: 7px 10px; border-bottom: 1px solid %s; font-size: 13px; }"
		".fakture-bar label { margin: 0 6px; }"
		".fakture-bar button { background: %s; color: inherit; border: none; box-shadow: none; text-shadow: none; border-radius: 6px; min-height: 28px; padding: 0 10px; }"
		".fakture-bar button:hover { background: %s; }"
		".fakture-loader { background: %s; color: %s; font-size: 13px; }"
		, t[0], t[1], t[2], t[3], t[4], t[0], t[1]);
	gtk_css_provider_load_from_data(provider, css, -1);
	g_free(css);
}

// Prikazuje sajt umesto dela za ličnu kartu. Već otvoren sajt ostaje gde je bio,
// osim ako je navedeno load. Vraća 0 ako prozor nije očekivan.
int fakture_show(void *window, const char *data_dir, const char *cache_dir, const char *uri, int load, int dark) {
	GtkWidget *box = window ? gtk_window_get_child(GTK_WINDOW(window)) : NULL;
	if (!box || !GTK_IS_BOX(box)) return 0;
	set_style(dark);
	if (!app.main) {
		GtkWidget *local = gtk_widget_get_last_child(box);
		if (!local || !WEBKIT_IS_WEB_VIEW(local)) return 0;
		app.local = local;
		if (!app.session) {
			app.keep = TRUE;
			app.entry_file = g_build_filename(data_dir, "pocetna", NULL);
			app.context = webkit_web_context_new();
			app.session = webkit_network_session_new(data_dir, cache_dir);
			char *cookies = g_build_filename(data_dir, "cookies.sqlite", NULL);
			webkit_cookie_manager_set_persistent_storage(webkit_network_session_get_cookie_manager(app.session),
				cookies, WEBKIT_COOKIE_PERSISTENT_STORAGE_SQLITE);
			g_free(cookies);
			g_signal_connect(app.session, "download-started", G_CALLBACK(on_download), NULL);
		}
		app.main = view_new(GTK_WINDOW(window), NULL);
		gtk_box_append(GTK_BOX(box), app.main->panel);
		load = 1;
	}
	if (load) {
		app.opening_account = g_str_has_suffix(uri, "/index.php");
		loader_show(app.main->loader, dark);
		webkit_web_view_load_uri(app.main->web, uri);
	}
	gtk_widget_set_visible(app.local, FALSE);
	gtk_widget_set_visible(app.main->panel, TRUE);
	gtk_widget_grab_focus(GTK_WIDGET(app.main->web));
	return 1;
}
