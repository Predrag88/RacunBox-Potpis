package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"golang.org/x/sys/windows"
)

// racunbox.rs u prozoru aplikacije. Sajt je u zasebnom WebView2 okruženju, sa
// svojim procesom i kolačićima, bez veze ka funkcijama aplikacije: jedino što
// strana može da pošalje su poruke iz siteScript. Traku iznad sajta i animaciju
// crta interfejs (#site), a ovaj prozor stoji ispod trake.
type siteView struct {
	window  *application.WebviewWindow
	parent  uintptr
	host    uintptr // prozor u kome je sajt
	web     *edge.Chromium
	home    func()
	keep    bool // korisnik nije isključio „Zapamti me“
	account bool // otvara se nalog, a ne prijava ili početna strana
	shown   bool
	ready   bool // strana je stigla, animacija se sklanja
	load    int  // redni broj učitavanja
	place   string
}

const (
	siteBar      = 44 // visina trake u CSS pikselima, ista kao u style.css
	siteLogin    = "https://racunbox.rs/login.php?izvor=aplikacija"
	siteKeepDays = 30
	siteMaxWait  = 8 * time.Second // najduže čekanje da strana stigne
)

var site *siteView

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	createWindowEx   = user32.NewProc("CreateWindowExW")
	setWindowPos     = user32.NewProc("SetWindowPos")
	showWindow       = user32.NewProc("ShowWindow")
	getClientRect    = user32.NewProc("GetClientRect")
	getDpiForWindow  = user32.NewProc("GetDpiForWindow")
	siteAllowedLinks = []string{"http", "https", "mailto", "tel", "sms", "viber", "whatsapp"}
)

// Linkovi ka drugim sajtovima, pošta i telefon idu u programe van aplikacije.
// Preusmeravanja (npr. plaćanje u banci) ostaju u prozoru.
const siteScript = `if (window === top) (() => {
  const send = message => window.chrome.webview.postMessage(JSON.stringify(message));
  const ours = url => url.protocol === 'https:' && (url.hostname === 'racunbox.rs' || url.hostname.endsWith('.racunbox.rs'));
  addEventListener('click', event => {
    const link = event.target.closest?.('a[href]');
    if (!link || !event.isTrusted) return;
    const url = new URL(link.href, location.href), web = /^https?:$/.test(url.protocol);
    if (web ? ours(url) : !/^(mailto|tel|sms|viber|whatsapp):$/.test(url.protocol)) return;
    event.preventDefault();
    send({ kind: 'link', value: url.href });
  }, true);
  addEventListener('DOMContentLoaded', () => {
    let state = '';
    if (ours(location)) {
      const path = location.pathname, has = s => !!document.querySelector(s);
      if (path === '/login.php' || path === '/register.php') state = 'login';
      else if (has('a[href*="logout"], form[action*="logout"]')) state = 'in';
      else if (has('a[href*="login.php"]')) state = 'out';
      else if ((path === '/' || path === '/index.php') && document.links.length > 3) state = 'in';
      const box = path === '/login.php' && document.querySelector('input[type=checkbox][name=remember]');
      if (box) {
        const tell = () => send({ kind: 'keep', value: box.checked ? 'da' : '' });
        box.checked = true; tell(); box.addEventListener('change', tell);
      }
    }
    send({ kind: 'page', value: state, host: ours(location) ? '' : location.hostname });
  });
})();`

func siteFile() string {
	config, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(config, "racunbox-karta", "racunbox.rs", "pocetna")
}

// accountPath vraća putanju prve strane naloga, ili "" ako korisnik nije prijavljen.
func accountPath() string {
	path, err := os.ReadFile(siteFile())
	if err != nil || len(path) < 2 || path[0] != '/' {
		return ""
	}
	return string(path)
}

func showFakture(window *application.WebviewWindow, address string, load, _ bool, home func()) error {
	var err error
	application.InvokeSync(func() {
		if site == nil {
			if site, err = newSiteView(window); err != nil {
				return
			}
			load = true
		}
		site.home, site.shown = home, true
		if load {
			site.account = strings.HasSuffix(address, "/index.php")
			site.place = "racunbox.rs"
			site.navigate(address)
		}
		site.update()
	})
	return err
}

func newSiteView(window *application.WebviewWindow) (*siteView, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	// Prijava na sajt se čuva samo za ovog korisnika računara.
	data := filepath.Join(cache, "racunbox-karta", "racunbox.rs")
	if err := errors.Join(os.MkdirAll(data, 0o700), os.MkdirAll(filepath.Dir(siteFile()), 0o700)); err != nil {
		return nil, err
	}
	s := &siteView{window: window, parent: uintptr(window.NativeWindow()), keep: true}
	class, _ := syscall.UTF16PtrFromString("STATIC")
	const child, clipChildren, clipSiblings = 0x40000000, 0x02000000, 0x04000000
	s.host, _, err = createWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, child|clipChildren|clipSiblings, 0, 0, 100, 100, s.parent, 0, 0, 0)
	if s.host == 0 {
		return nil, err
	}
	s.web = edge.NewChromium()
	s.web.DataPath = data
	s.web.MessageCallback = func(message string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		s.message(message)
	}
	s.web.MessageWithAdditionalObjectsCallback = s.web.MessageCallback
	s.web.NavigationCompletedCallback = func(*edge.ICoreWebView2, *edge.ICoreWebView2NavigationCompletedEventArgs) {
		s.debug("strana je stigla")
		s.arrived()
	}
	if !s.web.Embed(s.host) {
		return nil, errors.New("prozor nije spreman")
	}
	s.web.Init(siteScript)
	for _, event := range []events.WindowEventType{events.Common.WindowDidResize, events.Common.WindowDPIChanged} {
		window.OnWindowEvent(event, func(*application.WindowEvent) { application.InvokeAsync(s.layout) })
	}
	return s, nil
}

func (s *siteView) navigate(address string) {
	s.ready = false
	s.load++
	current := s.load
	time.AfterFunc(siteMaxWait, func() {
		application.InvokeAsync(func() {
			if current == s.load {
				s.arrived()
			}
		})
	})
	s.web.Navigate(address)
}

// debug piše tok učitavanja samo kad je zadat RACUNBOX_LOG (za testove).
func (s *siteView) debug(args ...any) {
	if os.Getenv("RACUNBOX_LOG") != "" {
		log.Println(append([]any{"sajt:"}, args...)...)
	}
}

func (s *siteView) arrived() {
	if !s.ready && !s.account {
		s.ready = true
		s.update()
	}
}

// update javlja interfejsu šta da prikaže i postavlja prozor sa sajtom.
func (s *siteView) update() {
	if s.shown {
		application.Get().Event.Emit("site", map[string]any{"loading": !s.ready, "place": s.place})
	}
	s.layout()
	command := uintptr(0) // SW_HIDE
	if s.shown && s.ready {
		command = 5 // SW_SHOW
	}
	showWindow.Call(s.host, command)
	// WebView2 napravljen u sakrivenom prozoru se ne iscrtava dok mu se to ne kaže.
	if command != 0 {
		s.debug("prikaz", s.web.Show())
		s.web.Focus()
	} else {
		s.debug("sakriveno", s.web.Hide())
	}
}

// layout drži sajt ispod trake u svakoj veličini prozora i razmeri ekrana.
func (s *siteView) layout() {
	var r struct{ left, top, right, bottom int32 }
	getClientRect.Call(s.parent, uintptr(unsafe.Pointer(&r)))
	dpi, _, _ := getDpiForWindow.Call(s.parent)
	if dpi == 0 {
		dpi = 96
	}
	bar := int32(siteBar * dpi / 96)
	const noActivate = 0x10
	setWindowPos.Call(s.host, 0, 0, uintptr(bar), uintptr(max(r.right, 1)), uintptr(max(r.bottom-bar, 1)), noActivate)
	s.web.Resize()
}

func siteAction(action string) {
	application.InvokeAsync(func() {
		s := site
		if s == nil {
			return
		}
		switch action {
		case "home":
			s.goHome()
		case "reload":
			s.web.Eval("location.reload()")
		case "back": // sa prve strane se vraća na početni ekran
			if !s.ready {
				s.goHome()
				return
			}
			s.web.Eval(`history.length > 1 && window.navigation?.canGoBack !== false ? history.back() : window.chrome.webview.postMessage('{"kind":"home"}')`)
		}
	})
}

func (s *siteView) goHome() {
	s.shown = false
	s.update()
	s.home()
}

func (s *siteView) message(text string) {
	var m struct{ Kind, Value, Host string }
	if json.Unmarshal([]byte(text), &m) != nil {
		return
	}
	s.debug("poruka", m.Kind, m.Value, m.Host)
	switch m.Kind {
	case "home":
		s.goHome()
	case "keep":
		s.keep = m.Value != ""
	case "link":
		if u, err := url.Parse(m.Value); err == nil && contains(siteAllowedLinks, u.Scheme) {
			application.Get().Browser.OpenURL(m.Value)
		}
	case "page":
		s.place = "racunbox.rs"
		if m.Host != "" {
			s.place = "Drugi sajt: " + m.Host
		}
		// Dok fajl „pocetna“ postoji, aplikacija nudi nalog umesto prijave.
		opening := s.account
		s.account = false
		switch m.Value {
		case "in":
			os.WriteFile(siteFile(), []byte("/index.php"), 0o600)
			if s.keep {
				s.keepCookies()
			}
		case "out", "login":
			os.Remove(siteFile())
			if opening && m.Value == "out" { // prijava je istekla
				s.navigate(siteLogin)
				return
			}
		}
		s.ready = true
		s.update()
	}
}

func contains(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

// --- Kolačić prijave
// PHP ga šalje bez roka, pa bi nestao čim se aplikacija zatvori. Zato dobija rok,
// osim ako je korisnik isključio „Zapamti me“.
func (s *siteView) keepCookies() {
	manager, err := s.web.GetCookieManager()
	if err != nil {
		return
	}
	getCookies(manager, "https://racunbox.rs/", func(list *edge.ICoreWebView2CookieList) {
		defer manager.Release()
		if list == nil {
			return
		}
		count, _ := list.GetCount()
		for i := range count {
			cookie, err := list.GetItem(i)
			if err != nil {
				continue
			}
			name, _ := cookie.GetName()
			expires, _ := cookie.GetExpires() // -1 za kolačić bez roka
			until := time.Now().Add(siteKeepDays * 24 * time.Hour)
			if name == "PHPSESSID" && expires < float64(until.Unix())-siteKeepDays/2*86400 {
				if cookie.PutExpires(float64(until.Unix())) == nil {
					manager.AddOrUpdateCookie(cookie)
				}
			}
			cookie.Release()
		}
	})
}

// cookieHandler je COM objekat ICoreWebView2GetCookiesCompletedHandler. Biblioteka
// GetCookies zove bez njega, a WebView2 odgovor šalje tek naknadno.
type cookieHandler struct {
	table *[4]uintptr
	done  func(*edge.ICoreWebView2CookieList)
}

var cookieTable = [4]uintptr{
	syscall.NewCallback(func(this, _ uintptr, out *uintptr) uintptr { // QueryInterface
		*out = this
		return 0
	}),
	syscall.NewCallback(func(uintptr) uintptr { return 1 }), // AddRef
	syscall.NewCallback(func(uintptr) uintptr { return 1 }), // Release
	syscall.NewCallback(func(this uintptr, result uintptr, list *edge.ICoreWebView2CookieList) uintptr {
		if h := pendingCookies[this]; h != nil {
			delete(pendingCookies, this)
			if result != 0 {
				list = nil
			}
			h.done(list)
		}
		return 0
	}),
}

var pendingCookies = map[uintptr]*cookieHandler{} // čuva objekat dok WebView2 ne odgovori

func getCookies(manager *edge.ICoreWebView2CookieManager, address string, done func(*edge.ICoreWebView2CookieList)) {
	h := &cookieHandler{table: &cookieTable, done: done}
	this := uintptr(unsafe.Pointer(h))
	pendingCookies[this] = h
	uri, _ := syscall.UTF16PtrFromString(address)
	table := *(**[6]uintptr)(unsafe.Pointer(manager)) // GetCookies je šesta metoda
	if r, _, _ := syscall.SyscallN(table[5], uintptr(unsafe.Pointer(manager)), uintptr(unsafe.Pointer(uri)), this); r != 0 {
		delete(pendingCookies, this)
		done(nil)
	}
}
