//go:build darwin && cgo

// racunbox.rs u prozoru aplikacije, isto što i fakture_linux.c. Sajt ima svoj
// WKWebView i svoje kolačiće, bez "wails" adresa i veze ka Go kodu, pa nema
// pristup kartici, PIN-u ni funkcijama aplikacije.
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include "fakture.h"
#import "loader_darwin.h"

extern void faktureHome(void);

#define KEEP_DAYS 30
// Najduže čekanje na slike i skripte pošto je strana stigla.
#define LOADER_MAX 2.5
static NSString *const LOGIN = @"https://racunbox.rs/login.php?izvor=aplikacija";

// Dugme kao na Linuxu: ravno, u boji --mist iz tokens.css.
@interface FlatButton : NSButton
@end

@implementation FlatButton {
	BOOL hover;
}
+ (instancetype)title:(NSString *)title target:(id)target action:(SEL)action {
	FlatButton *b = [FlatButton buttonWithTitle:title target:target action:action];
	b.bordered = NO;
	b.font = [NSFont systemFontOfSize:13];
	b.focusRingType = NSFocusRingTypeDefault;
	[b addTrackingArea:[[NSTrackingArea alloc] initWithRect:NSZeroRect
		options:NSTrackingMouseEnteredAndExited | NSTrackingActiveInKeyWindow | NSTrackingInVisibleRect owner:b userInfo:nil]];
	return b;
}
- (NSSize)intrinsicContentSize {
	NSSize size = super.intrinsicContentSize;
	return NSMakeSize(ceil(size.width) + 20, 28);
}
- (void)mouseEntered:(NSEvent *)e { hover = YES; self.needsDisplay = YES; }
- (void)mouseExited:(NSEvent *)e { hover = NO; self.needsDisplay = YES; }
- (void)drawRect:(NSRect)dirty {
	BOOL dark = [self.effectiveAppearance bestMatchFromAppearancesWithNames:@[ NSAppearanceNameAqua, NSAppearanceNameDarkAqua ]] == NSAppearanceNameDarkAqua;
	BOOL strong = hover || self.highlighted;
	double c = (dark ? (strong ? 0x2f : 0x26) : (strong ? 0xe0 : 0xe9)) / 255., t = (dark ? 0xe8 : 0x25) / 255.;
	[[NSColor colorWithSRGBRed:c green:c blue:c alpha:1] setFill];
	[[NSBezierPath bezierPathWithRoundedRect:self.bounds xRadius:6 yRadius:6] fill];
	NSDictionary *style = @{NSFontAttributeName: self.font, NSForegroundColorAttributeName: [NSColor colorWithSRGBRed:t green:t blue:t alpha:1]};
	NSSize size = [self.title sizeWithAttributes:style];
	[self.title drawAtPoint:NSMakePoint((self.bounds.size.width - size.width) / 2, (self.bounds.size.height - size.height) / 2) withAttributes:style];
}
@end

@interface FaktureView : NSObject <WKNavigationDelegate, WKUIDelegate, WKDownloadDelegate, NSWindowDelegate>
@property(strong) WKWebView *web;
@property(strong) NSView *panel;
@property(strong) NSStackView *notice;
@property(strong) NSTextField *place, *noticeText;
@property(strong) NSButton *noticeOpen;
@property(strong) LoaderView *loader; // nema je u prozorima koje otvori sajt
@property(weak) NSWindow *window;
@property(strong) NSURL *saved;
@property NSUInteger loadCount;
@end

@interface FaktureMessages : NSObject <WKScriptMessageHandler>
@end

static FaktureView *mainView;
static NSMutableArray<FaktureView *> *popups;
static NSArray<NSView *> *localViews; // deo aplikacije za ličnu kartu
static NSString *entryFile;
static BOOL keep = YES;      // korisnik nije isključio "Zapamti me"
static BOOL openingAccount;  // otvara se nalog, a ne prijava ili početna strana
static BOOL darkTheme;

static BOOL ours(NSURL *url) {
	NSString *host = url.host.lowercaseString;
	return [url.scheme.lowercaseString isEqual:@"https"] && ([host isEqual:@"racunbox.rs"] || [host hasSuffix:@".racunbox.rs"]);
}

static BOOL isWeb(NSURL *url) { return [@[ @"http", @"https" ] containsObject:url.scheme.lowercaseString ?: @""]; }

// Zaseban JavaScript svet: sajt ne vidi ni ove skripte ni njihove poruke.
static WKContentWorld *appWorld(void) { return [WKContentWorld worldWithName:@"aplikacija"]; }

static WKWebViewConfiguration *newConfiguration(void) {
	WKWebViewConfiguration *config = [WKWebViewConfiguration new];
	if (@available(macOS 14.0, *))
		config.websiteDataStore = [WKWebsiteDataStore dataStoreForIdentifier:[[NSUUID alloc] initWithUUIDString:@"6B0D7F0E-52C1-4C55-9E0A-7A3C1F4E9D21"]];
	FaktureMessages *messages = [FaktureMessages new];
	WKUserContentController *content = config.userContentController;
	// "Zapamti me" je unapred štiklirano; korisnik može da ga isključi.
	[content addScriptMessageHandler:messages contentWorld:appWorld() name:@"zapamti"];
	[content addUserScript:[[WKUserScript alloc] initWithSource:
		@"if (location.hostname === 'racunbox.rs' && location.pathname === '/login.php') {"
		"const box = document.querySelector('input[type=checkbox][name=remember]'); if (box) {"
		"const tell = () => window.webkit.messageHandlers.zapamti.postMessage(box.checked);"
		"box.checked = true; tell(); box.addEventListener('change', tell); } }"
		injectionTime:WKUserScriptInjectionTimeAtDocumentEnd forMainFrameOnly:YES inContentWorld:appWorld()]];
	// WKWebView sam ne podržava window.print().
	[content addScriptMessageHandler:messages contentWorld:WKContentWorld.pageWorld name:@"stampaj"];
	[content addUserScript:[[WKUserScript alloc] initWithSource:
		@"window.print = () => window.webkit.messageHandlers.stampaj.postMessage(null);"
		injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES inContentWorld:WKContentWorld.pageWorld]];
	return config;
}

static NSTextField *newLabel(NSString *text) {
	NSTextField *label = [NSTextField labelWithString:text];
	label.lineBreakMode = NSLineBreakByTruncatingMiddle;
	[label setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
	[label setContentCompressionResistancePriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
	return label;
}

static NSStackView *newRow(NSArray<NSView *> *views) {
	NSStackView *row = [NSStackView stackViewWithViews:views];
	row.spacing = 6;
	row.edgeInsets = NSEdgeInsetsMake(7, 10, 8, 10);
	return row;
}

static void applyTheme(FaktureView *v) {
	v.panel.appearance = [NSAppearance appearanceNamed:darkTheme ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
	CGFloat c = darkTheme ? 0x14 / 255. : 0xf5 / 255.; // --bg iz tokens.css
	v.panel.layer.backgroundColor = [NSColor colorWithSRGBRed:c green:c blue:c alpha:1].CGColor;
	// Izgled strane bira sajt, a ne tema aplikacije.
	v.web.appearance = NSApp.effectiveAppearance;
}

@implementation FaktureMessages
- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)message {
	if ([message.name isEqual:@"zapamti"]) {
		keep = [message.body isKindOfClass:NSNumber.class] && [message.body boolValue];
		return;
	}
	WKWebView *web = message.webView;
	if (!web.window) return;
	NSPrintInfo *info = [NSPrintInfo.sharedPrintInfo copy];
	info.horizontallyCentered = YES;
	info.verticallyCentered = NO;
	NSPrintOperation *op = [web printOperationWithPrintInfo:info];
	op.view.frame = web.bounds; // bez ovoga je odštampana strana prazna
	[op runOperationModalForWindow:web.window delegate:nil didRunSelector:NULL contextInfo:NULL];
}
@end

@implementation FaktureView

- (instancetype)initWithConfiguration:(WKWebViewConfiguration *)config popup:(BOOL)popup {
	self = [super init];
	self.web = [[WKWebView alloc] initWithFrame:NSMakeRect(0, 0, 1000, 700) configuration:config];
	self.web.navigationDelegate = self;
	self.web.UIDelegate = self;
	[self.web addObserver:self forKeyPath:@"URL" options:0 context:NULL];

	self.place = newLabel(@"racunbox.rs");
	NSButton *back = [FlatButton title:@"←  Nazad" target:self action:@selector(back:)];
	NSButton *home = [FlatButton title:@"Početni ekran" target:self action:@selector(home:)];
	NSButton *reload = [FlatButton title:@"Osveži" target:self action:@selector(reload:)];
	NSStackView *bar = newRow(popup ? @[ back, reload, self.place ] : @[ back, home, reload, self.place ]);

	self.noticeText = newLabel(@"");
	self.noticeOpen = [FlatButton title:@"Otvori" target:self action:@selector(openSaved:)];
	self.notice = newRow(@[ self.noticeText, self.noticeOpen, [FlatButton title:@"Zatvori" target:self action:@selector(closeNotice:)] ]);
	self.notice.hidden = YES;

	NSStackView *stack = [NSStackView stackViewWithViews:@[ bar, self.web, self.notice ]];
	stack.orientation = NSUserInterfaceLayoutOrientationVertical;
	stack.spacing = 0;
	stack.wantsLayer = YES;
	for (NSView *view in stack.arrangedSubviews)
		[view.widthAnchor constraintEqualToAnchor:stack.widthAnchor].active = YES;
	[self.web setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationVertical];
	[self.web setContentCompressionResistancePriority:1 forOrientation:NSLayoutConstraintOrientationVertical];
	self.panel = stack;
	if (!popup) {
		self.loader = [LoaderView new];
		self.loader.translatesAutoresizingMaskIntoConstraints = NO;
		[stack addSubview:self.loader];
		[NSLayoutConstraint activateConstraints:@[
			[self.loader.leadingAnchor constraintEqualToAnchor:self.web.leadingAnchor],
			[self.loader.trailingAnchor constraintEqualToAnchor:self.web.trailingAnchor],
			[self.loader.topAnchor constraintEqualToAnchor:self.web.topAnchor],
			[self.loader.bottomAnchor constraintEqualToAnchor:self.web.bottomAnchor],
		]];
	}
	applyTheme(self);
	return self;
}

- (void)dealloc { [_web removeObserver:self forKeyPath:@"URL"]; }

// Traka uvek kaže gde je korisnik, jer prozor nema polje za adresu.
- (void)observeValueForKeyPath:(NSString *)k ofObject:(id)o change:(NSDictionary *)c context:(void *)x {
	NSURL *url = self.web.URL;
	self.place.stringValue = isWeb(url) && !ours(url) ? [@"Drugi sajt: " stringByAppendingString:url.host ?: @""] : @"racunbox.rs";
}

- (void)showNotice:(NSString *)text saved:(NSURL *)saved {
	self.saved = saved;
	self.noticeText.stringValue = text;
	self.noticeOpen.hidden = saved == nil;
	self.notice.hidden = NO;
}

- (void)closeNotice:(id)sender { self.notice.hidden = YES; }
- (void)reload:(id)sender { [self.web reload]; }

- (void)openSaved:(id)sender {
	if (self.saved) [NSWorkspace.sharedWorkspace openURL:self.saved];
	self.notice.hidden = YES;
}

- (void)home:(id)sender {
	self.panel.hidden = YES;
	for (NSView *view in localViews) view.hidden = NO;
	[self.window makeFirstResponder:localViews.firstObject];
	faktureHome();
}

// Nazad uvek radi: na prethodnu stranu sajta, a sa prve na početni ekran.
- (void)back:(id)sender {
	if (self.web.canGoBack) [self.web goBack];
	else if (self == mainView) [self home:sender];
	else [self.window close];
}

// --- Prijava
// PHP šalje kolačić prijave bez roka, pa bi nestao čim se aplikacija zatvori.
// Zato dobija rok, osim ako je korisnik isključio "Zapamti me".
- (void)keepCookies {
	WKHTTPCookieStore *store = self.web.configuration.websiteDataStore.httpCookieStore;
	[store getAllCookies:^(NSArray<NSHTTPCookie *> *cookies) {
		for (NSHTTPCookie *cookie in cookies) {
			if (![cookie.name isEqual:@"PHPSESSID"] || ![cookie.domain hasSuffix:@"racunbox.rs"]) continue;
			if (cookie.expiresDate.timeIntervalSinceNow > KEEP_DAYS / 2 * 86400) continue;
			NSMutableDictionary *properties = [cookie.properties mutableCopy];
			[properties removeObjectForKey:NSHTTPCookieDiscard];
			[properties removeObjectForKey:NSHTTPCookieMaximumAge];
			properties[NSHTTPCookieExpires] = [NSDate dateWithTimeIntervalSinceNow:KEEP_DAYS * 86400];
			NSHTTPCookie *kept = [NSHTTPCookie cookieWithProperties:properties];
			if (kept) [store setCookie:kept completionHandler:nil];
		}
	}];
}

// Nalog i početna strana sajta imaju istu adresu, pa se razlikuju po linkovima
// za prijavu i odjavu. Dok fajl "pocetna" postoji, aplikacija nudi nalog.
- (void)checkAccount {
	if (!ours(self.web.URL)) return;
	NSString *script =
		@"(() => { const path = location.pathname, has = s => !!document.querySelector(s);"
		"if (path === '/login.php' || path === '/register.php') return 'login';"
		"if (has('a[href*=\"logout\"], form[action*=\"logout\"]')) return 'in';"
		"if (has('a[href*=\"login.php\"]')) return 'out';"
		"return (path === '/' || path === '/index.php') && document.links.length > 3 ? 'in' : ''; })()";
	[self.web evaluateJavaScript:script inFrame:nil inContentWorld:appWorld() completionHandler:^(id state, NSError *error) {
		BOOL redirect = NO;
		if ([state isEqual:@"in"]) {
			[@"/index.php" writeToFile:entryFile atomically:YES encoding:NSUTF8StringEncoding error:nil];
			if (keep) [self keepCookies];
		} else if ([state isEqual:@"out"] || [state isEqual:@"login"]) {
			[NSFileManager.defaultManager removeItemAtPath:entryFile error:nil];
			// Prijava je istekla: vodi pravo na prijavu, a ne na početnu stranu sajta.
			redirect = openingAccount && [state isEqual:@"out"];
			if (redirect) [self.web loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:LOGIN]]];
		}
		openingAccount = NO;
		if (!redirect) [self.loader hide];
	}];
}

// --- Učitavanje
- (void)webView:(WKWebView *)w didStartProvisionalNavigation:(WKNavigation *)n { self.loadCount++; }

- (void)webView:(WKWebView *)w didCommitNavigation:(WKNavigation *)n {
	NSUInteger current = self.loadCount;
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(LOADER_MAX * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
		if (current == self.loadCount) [self.loader hide];
	});
}

- (void)webView:(WKWebView *)w didFinishNavigation:(WKNavigation *)n {
	if (self != mainView) return;
	// Kad se otvara nalog, checkAccount možda tek vodi na prijavu.
	if (!openingAccount || !ours(w.URL)) [self.loader hide];
	[self checkAccount];
}

- (void)failed:(NSError *)error {
	// Prekinuto učitavanje i preuzimanje fajla nisu greške.
	if (error.code == NSURLErrorCancelled || [error.domain isEqual:@"WebKitErrorDomain"]) return;
	[self.loader hide];
	NSURL *url = error.userInfo[NSURLErrorFailingURLErrorKey] ?: [NSURL URLWithString:@"https://racunbox.rs/"];
	NSString *link = [[url.absoluteString stringByReplacingOccurrencesOfString:@"&" withString:@"&amp;"] stringByReplacingOccurrencesOfString:@"\"" withString:@"&quot;"];
	[self.web loadHTMLString:[NSString stringWithFormat:
		@"<!doctype html><meta charset=utf-8><title>RačunBox</title><meta name=color-scheme content='light dark'>"
		"<style>body{font:14px sans-serif;display:grid;place-content:center;height:90vh;text-align:center}h1{font-size:18px;font-weight:500}</style>"
		"<h1>RačunBox trenutno nije dostupan</h1><p>Proverite internet vezu, pa pokušajte ponovo.<br>Lična karta i potpis rade i bez interneta.</p><p><a href=\"%@\">Pokušaj ponovo</a></p>", link] baseURL:nil];
}
- (void)webView:(WKWebView *)w didFailProvisionalNavigation:(WKNavigation *)n withError:(NSError *)e { [self failed:e]; }
- (void)webView:(WKWebView *)w didFailNavigation:(WKNavigation *)n withError:(NSError *)e { [self failed:e]; }
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)w {
	[self.loader hide];
	[w reload];
}

- (void)webView:(WKWebView *)w decidePolicyForNavigationAction:(WKNavigationAction *)a decisionHandler:(void (^)(WKNavigationActionPolicy))decide {
	NSURL *url = a.request.URL;
	BOOL click = a.navigationType == WKNavigationTypeLinkActivated;
	NSArray *apps = @[ @"mailto", @"tel", @"sms", @"viber", @"whatsapp" ];
	// Pošta, telefon i linkovi ka drugim sajtovima idu u programe van aplikacije.
	// Preusmeravanja (npr. plaćanje u banci) ostaju u prozoru.
	if ([apps containsObject:url.scheme.lowercaseString ?: @""] || (click && isWeb(url) && !ours(url))) {
		if (click) [NSWorkspace.sharedWorkspace openURL:url];
		decide(WKNavigationActionPolicyCancel);
	} else {
		decide(a.shouldPerformDownload ? WKNavigationActionPolicyDownload : WKNavigationActionPolicyAllow);
	}
}

- (void)webView:(WKWebView *)w decidePolicyForNavigationResponse:(WKNavigationResponse *)r decisionHandler:(void (^)(WKNavigationResponsePolicy))decide {
	NSString *disposition = [r.response isKindOfClass:NSHTTPURLResponse.class] ? [(NSHTTPURLResponse *)r.response valueForHTTPHeaderField:@"Content-Disposition"] : nil;
	BOOL attachment = [disposition.lowercaseString hasPrefix:@"attachment"];
	decide(attachment || !r.canShowMIMEType ? WKNavigationResponsePolicyDownload : WKNavigationResponsePolicyAllow);
}

// --- Preuzimanje fajlova, npr. PDF fakture
- (void)webView:(WKWebView *)w navigationAction:(WKNavigationAction *)a didBecomeDownload:(WKDownload *)d { d.delegate = self; }
- (void)webView:(WKWebView *)w navigationResponse:(WKNavigationResponse *)r didBecomeDownload:(WKDownload *)d { d.delegate = self; }

- (void)download:(WKDownload *)d decideDestinationUsingResponse:(NSURLResponse *)r suggestedFilename:(NSString *)name completionHandler:(void (^)(NSURL *))done {
	NSSavePanel *save = [NSSavePanel savePanel];
	save.nameFieldStringValue = name.length ? name : @"dokument";
	save.directoryURL = [NSFileManager.defaultManager URLsForDirectory:NSDownloadsDirectory inDomains:NSUserDomainMask].firstObject;
	[self.loader hide];
	[save beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse response) {
		NSURL *url = response == NSModalResponseOK ? save.URL : nil;
		// Dijalog je već pitao za zamenu, a WKDownload ne prepisuje postojeći fajl.
		if (url) [NSFileManager.defaultManager removeItemAtURL:url error:nil];
		self.saved = url;
		done(url);
	}];
}

- (void)downloadDidFinish:(WKDownload *)d {
	if (self.saved) [self showNotice:[@"Sačuvano: " stringByAppendingString:self.saved.lastPathComponent] saved:self.saved];
}

- (void)download:(WKDownload *)d didFailWithError:(NSError *)error resumeData:(NSData *)data {
	if (error.code != NSURLErrorCancelled) [self showNotice:@"Fajl nije preuzet. Pokušajte ponovo." saved:nil];
}

// --- Prozori i pitanja koja otvara sajt
- (WKWebView *)webView:(WKWebView *)w createWebViewWithConfiguration:(WKWebViewConfiguration *)config forNavigationAction:(WKNavigationAction *)a windowFeatures:(WKWindowFeatures *)f {
	NSURL *url = a.request.URL;
	if (isWeb(url) && !ours(url)) { // target="_blank" ka drugom sajtu
		[NSWorkspace.sharedWorkspace openURL:url];
		return nil;
	}
	FaktureView *view = [[FaktureView alloc] initWithConfiguration:config popup:YES];
	NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1000, 780)
		styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskResizable | NSWindowStyleMaskMiniaturizable
		backing:NSBackingStoreBuffered defer:NO];
	window.releasedWhenClosed = NO;
	window.title = @"RačunBox";
	window.contentView = view.panel;
	window.delegate = view;
	view.window = window;
	[popups addObject:view];
	[window center];
	[window makeKeyAndOrderFront:nil];
	return view.web;
}

- (void)webViewDidClose:(WKWebView *)w {
	if (self != mainView) [self.window close];
}

- (void)windowWillClose:(NSNotification *)n {
	// Prozor se gasi do kraja pre nego što se oslobodi.
	dispatch_async(dispatch_get_main_queue(), ^{ [popups removeObject:self]; });
}

- (NSAlert *)alert:(NSString *)message cancel:(BOOL)cancel {
	NSAlert *alert = [NSAlert new];
	alert.messageText = @"RačunBox";
	alert.informativeText = message;
	[alert addButtonWithTitle:@"U redu"];
	if (cancel) [alert addButtonWithTitle:@"Odustani"];
	return alert;
}

- (void)webView:(WKWebView *)w runJavaScriptAlertPanelWithMessage:(NSString *)m initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(void))done {
	[[self alert:m cancel:NO] beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) { done(); }];
}

- (void)webView:(WKWebView *)w runJavaScriptConfirmPanelWithMessage:(NSString *)m initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(BOOL))done {
	[[self alert:m cancel:YES] beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) { done(r == NSAlertFirstButtonReturn); }];
}

- (void)webView:(WKWebView *)w runJavaScriptTextInputPanelWithPrompt:(NSString *)m defaultText:(NSString *)text initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(NSString *))done {
	NSAlert *alert = [self alert:m cancel:YES];
	NSTextField *input = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 260, 24)];
	input.stringValue = text ?: @"";
	alert.accessoryView = input;
	[alert beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) { done(r == NSAlertFirstButtonReturn ? input.stringValue : nil); }];
}

- (void)webView:(WKWebView *)w runOpenPanelWithParameters:(WKOpenPanelParameters *)p initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(NSArray<NSURL *> *))done {
	NSOpenPanel *open = [NSOpenPanel openPanel];
	open.allowsMultipleSelection = p.allowsMultipleSelection;
	open.canChooseDirectories = p.allowsDirectories;
	[open beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) { done(r == NSModalResponseOK ? open.URLs : nil); }];
}
@end

// Prikazuje sajt umesto dela za ličnu kartu. Već otvoren sajt ostaje gde je bio,
// osim ako je navedeno load. Vraća 0 ako prozor nije očekivan.
int fakture_show(void *handle, const char *data_dir, const char *cache_dir, const char *uri, int load, int dark) {
	NSWindow *window = (__bridge NSWindow *)handle;
	NSView *content = window.contentView;
	if (!content) return 0;
	darkTheme = dark != 0;
	if (!mainView) {
		popups = [NSMutableArray new];
		entryFile = [@(data_dir) stringByAppendingPathComponent:@"pocetna"];
		mainView = [[FaktureView alloc] initWithConfiguration:newConfiguration() popup:NO];
		mainView.window = window;
		mainView.panel.frame = content.bounds;
		mainView.panel.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
		mainView.panel.translatesAutoresizingMaskIntoConstraints = YES;
		mainView.panel.hidden = YES;
		[content addSubview:mainView.panel];
		load = 1;
	}
	applyTheme(mainView);
	if (mainView.panel.hidden) {
		NSMutableArray *visible = [NSMutableArray new];
		for (NSView *view in content.subviews)
			if (view != mainView.panel && !view.hidden) [visible addObject:view];
		localViews = visible;
	}
	if (load) {
		openingAccount = [@(uri) hasSuffix:@"/index.php"];
		[mainView.loader showDark:darkTheme];
		[mainView.web loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:@(uri)]]];
	}
	mainView.panel.hidden = NO;
	for (NSView *view in localViews) view.hidden = YES;
	[window makeFirstResponder:mainView.web];
	return 1;
}
