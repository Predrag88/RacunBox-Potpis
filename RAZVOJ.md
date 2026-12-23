# Razvoj

Tehnička beleška za RačunBox Potpis. Opis programa je u [README.md](README.md).

Čitač lične karte, saobraćajne dozvole i zdravstvene knjižice. Prikazuje i kopira
podatke, čuva ih i štampa, menja PIN lične karte, potpisuje PDF sertifikatom sa
kartice, podešava browsere za eUpravu i zamenjuje SmartBox za ePoreze.

- `./build.sh` pokreće testove i pravi `bin/racunbox-potpis` (treba samo Podman)
- `./build.sh paketi` pravi `.rpm` i `.deb` u `dist/` (verzija je u fajlu `VERSION`)
- `./build.sh windows` pravi instalaciju za Windows (mingw i NSIS u kontejneru)
- `./build-mac.sh` na Mac-u pravi `.dmg` za Apple Silicon i Intel
- grane `mac` i `windows` pokreću provere na GitHub-u; rezultati i slike idu u `mac-rezultati` i `windows-rezultati`
- oznaka `vX.Y.Z` pravi sve fajlove i objavljuje ih kao probnu verziju (`objava.yml`)
- `./install.sh` dodaje aplikaciju u meni trenutnog korisnika, `./install.sh --ukloni` je briše
- `test/token.sh` proverava potpis i ePoreze na softverskoj kartici (SoftHSM)
- `bin/racunbox-potpis --demo` prikazuje izmišljene podatke, bez čitača

Paketi rade na Fedori 44, Ubuntuu 24.04 i Debianu 13 i sami povlače sve što treba.
Bez paketa, na računaru moraju da budu instalirani `pcsc-lite`, `pcsc-lite-ccid`, `gtk4` i
`webkitgtk6.0`, a `pcscd.socket` uključen.

## Dizajn

Prati `DIZAJN_APLIKACIJE.txt` web aplikacije: `frontend/tokens.css` je prepisan
odatle, ikonice i logo takođe, a fontovi Inter i DM Mono su ugrađeni. Svetla tema je
podrazumevana (web koristi tamnu); izbor se pamti u `~/.config/racunbox-karta/settings.json`.

## Fakture (racunbox.rs)

Sajt se otvara u istom prozoru, ali u zasebnom WebKit kontekstu (`fakture_linux.c`):
bez `wails` adresa i veze ka Go kodu, pa nema pristup kartici, PIN-u ni funkcijama
aplikacije. Prijava se čuva u `~/.config/racunbox-karta/racunbox.rs/`, a posle nje
se sledeći put otvara nalog. Kolačić `PHPSESSID` dobija rok od 30 dana, osim ako
korisnik isključi „Zapamti me“; koliko sesija stvarno traje određuje i server. Linkovi ka drugim sajtovima idu u browser.
Adresa nosi oznaku `izvor=aplikacija`, bez podataka o korisniku. Na Macu
to radi `fakture_darwin.m` (WKWebView), a na Windowsu `fakture_windows.go` (WebView2 u
posebnom prozoru ispod trake; traku i animaciju crta interfejs). Dok se sajt učitava, preko njega je
animacija logotipa (`loader_linux.c`).

## Brzina sajta i OpenSC

Kad je instaliran OpenSC, WebKit preko p11-kit-a pri svakoj novoj vezi pretražuje i
karticu u čitaču, pa prvo otvaranje sajta traje oko 8 umesto 1,6 sekundi. Zato
aplikacija pri pokretanju (`p11kit_linux.go`) pravi `~/.config/pkcs11/modules/opensc.module`
sa `disable-in: WebKitNetworkProcess`, ako taj fajl ne postoji. To važi za sve WebKit
programe tog korisnika; fajl ostaje i posle uklanjanja aplikacije i sme da se obriše.

## Privatnost

Aplikacija ne šalje podatke na internet, osim otiska potpisa kad korisnik uključi vremenski žig. Dugmad za eUpravu, racunbox.rs i sajti.rs samo
otvaraju te stranice u browseru, bez podataka sa kartice. PIN koristi samo kad ga korisnik unese za
promenu PIN-a, potpis ili ePoreze, i nigde ga ne čuva. Potpisan PDF sadrži ceo
sertifikat, u kome je i JMBG. Podaci su samo u memoriji dok je
kartica u čitaču. Sačuvane fajlove može da čita samo vlasnik naloga.

## Prijava na eUpravu

„Prijavi se“ i „Registruj nalog“ po potrebi podese browser, isključe zamenu za SmartBox i otvore
stranu u novom Chrome-u (ili srodnom browseru) sa praznim, privremenim profilom. Chrome do gašenja
pamti otkazan izbor sertifikata, pa ga u starom prozoru više ne nudi. Profil se briše kad se prozor
zatvori. Bez takvog browsera otvara se podrazumevani.

„Podesi browsere“ kopira modul srb-id-pkcs11 v0.6.0 u `~/.local/share/racunbox-karta`
i upisuje ga u `pkcs11.txt` browsera (Chrome: `~/.pki/nssdb`, Firefox: profil).
Pored fajla ostaje kopija `pkcs11.txt.racunbox-backup`. „Ukloni podešavanje“ briše
samo taj upis. Radi na Linuxu (amd64); Flatpak browseri nisu podržani.

Na Macu dodatak `kartica.appex` (`packaging/mac/kartica`, CryptoTokenKit) predaje sertifikat „Auth“
sistemu, pa ga vide Safari, Chrome i drugi. PIN unosi sistemski prozor, a kartici se šalje samo iz
`RBAuth`, jednom po unosu. Sertifikate MUP-a u Keychain dodaje `kartica_darwin.go`, jer browser inače
ne nudi sertifikat. `test/kartica.sh` proverava dodatak na simuliranoj kartici. Potpis je lokalni
(ad-hoc); sa uključenim SIP-om i pravom karticom još nije probano.

Na Windowsu drajver `racunbox-kartica.dll` (`packaging/windows/kartica`, minidriver verzije 6) predaje
sertifikat „Auth“ sistemu, pa ga vide Chrome i Edge. Učitava ga Windows (Base Smart Card CSP/KSP), koji
i prikazuje prozor za PIN, a servis CertPropSvc stavlja sertifikat u „Personal“. Deo za karticu je isti
kao na Macu (`kartica.c`). `Drajver.exe` (`drajver.nsi`, instaliran kao „Drajver za ličnu kartu.exe“, jer Windows to ime prikazuje kad traži dozvolu) ga kao administrator stavlja u System32 i upisuje
ATR-ove; ATR koji već ima drugi drajver preskače. Mora da bude u System32, jer ga učitavaju i sistemski
procesi, pa ne sme da stoji u folderu koji korisnik može da menja. MUP sertifikate dodaje
`kartica_windows.go`. `test/kartica-windows.sh` proverava drajver na simuliranoj kartici u Wine-u.
Sa pravom karticom još nije probano. 32-bitni browseri nisu podržani.

Na Windowsu i Macu, kad to ne radi, otvara se Firefox sa
privremenim profilom (`portal_firefox.go`): modul se upisuje samo u njega, a korisnikov
profil se ne dira. Safari ne dozvoljava vezu sa zamenom za SmartBox, pa se ePorezi na Macu
otvaraju u drugom browseru.

Na Windowsu manifest uključuje UTF-8, jer se inače modul ne učitava kad ime korisnika ima
naša slova. Windows gasi servis za kartice kad nema čitača, pa se modul po potrebi učitava ponovo.

## Potpis i ePorezi

Potpis je PAdES-B, a sa vremenskim žigom PAdES-B-T (`timestamp.go`). Raniji potpisi u istom PDF-u ostaju važeći.
Žig je isključen dok ga korisnik ne uključi. Podrazumevani server je DigiCert (besplatan,
nije kvalifikovan po srpskom zakonu), a može i drugi, sa korisničkim imenom i lozinkom.
Lozinka se ne čuva i šalje se samo preko https. Ako žig ne stigne, dokument se ne čuva.
Više dokumenata se potpisuje uz jedan unos PIN-a (`batch.go`), a kopije idu u izabrani folder.
Postojeći fajl se ne prepisuje. PIN se kartici ponavlja samo ako ona posle uspešnog potpisa
ponovo zatraži prijavu.
Potpisuju se tačno oni bajtovi koji su prikazani u pregledu. Mesto oznake se bira
na strani, a rotirane strane su podržane.

Vidljiva oznaka (`stampText` i `stampImage` u `sign.go`) ima iste podatke i redosled kao u Adobe
Reader-u: levo naziv sertifikata, desno `DN` i vreme sa zonom. Crta se kao slika sa providnom
pozadinom, jer PDF fontovi biblioteke nemaju naša slova. Veličina 210 × 72 tačke je upisana i u
`sign.go` i u `frontend/app.js` (`STAMP`), pa se menja na oba mesta. JMBG može da se izostavi.

`verify.go` proverava potpise bez interneta: da li je sadržaj menjan, da li potpis
pokriva ceo dokument, da li je neki potpis uklonjen i da li je sertifikat izdao MUP
(MUPCA Građani 4). Druge izdavaoce ne prepoznaje, a opoziv ne proverava.

Zamena za SmartBox sluša samo na 127.0.0.1, dok je uključena, i prima samo
stranice ePoreza.

## Kod

- `reader.go` prati čitače i čita karticu
- `service.go` sadrži funkcije koje poziva interfejs
- `view.go` priprema podatke za prikaz
- `portal.go` otvara eUpravu, a `portal_linux.go` čist prozor browsera za nju
- `pin.go` menja PIN, `browsers.go` podešava browsere
- `sign.go` potpisuje PDF, `token_card.go` koristi karticu kroz PKCS#11
- `frontend/pdfjs/` je pdf.js 6.5.438 (Apache 2.0), crta pregled PDF-a
- `internal/` sadrži SmartBox kod iz Baš Čelika
- `frontend/` je interfejs (HTML, CSS, JS, bez npm-a)
- `card_test.go` testira čitanje sa simuliranom karticom

## Odluke i zamke

Stvari koje se ne vide iz koda, a koštale su vremena:

- **Pokvaren potpis nije uvek greška u proveri.** Kad se potpisan PDF ponovo sačuva (Chrome, Edge,
  sečenje, smanjivanje), sadržaj se pomeri i `ByteRange` više ne pokazuje na potpis. `resaved` u
  `verify.go` to prepoznaje i objašnjava. Nezavisna provera: `pdfsig fajl.pdf`.
- **Sertifikat za ePoreze mora da bude base64 sa dopunom** (`StdEncoding` u `internal/xmlsign`). Bez nje
  prijava ne radi samo kod nekih dužina sertifikata.
- **PIN se nikad ne ponavlja sam.** Posle 3 pogrešna pokušaja kartica se blokira. Testovi rade samo na
  softverskoj ili simuliranoj kartici.
- **Windows, WebView2:** kad se napravi u skrivenom prozoru ostaje prazan dok se ne pozove
  `web.Show()`, tj. `PutIsVisible(true)` (`fakture_windows.go`).
- **Windows, kodna strana:** bez UTF-8 manifesta modul se ne učitava iz foldera sa našim slovima.
- **Windows, `cardmod.h` iz mingw-a** ima pogrešne `CARD_PADDING_*` i staje na verziji 5. Zato postoji
  `minidrajver.h`, upoređen sa Microsoft-ovim zaglavljem.
- **macOS, Firefox:** prvi put može da čeka da korisnik klikne „Open“, pa izgleda kao da se zaglavio.
- **macOS, Safari i Chrome** ne koriste PKCS#11, nego samo CryptoTokenKit. Sertifikat nude tek kad je
  sertifikat izdavaoca u Keychain-u.
- **macOS, Safari** blokira `ws://127.0.0.1` sa https strane, pa ePorezi tu ne mogu da rade.
- **macOS 26** testu bez čitača daje prazan `TKSmartCard`, pa test mora da podmetne svoj.
- **Tuđi kod:** program eKarta je služio samo kao dokaz da dodatak za macOS može da radi. Kod nije preuzet.

## Objavljivanje

1. Broj u `VERSION`, linkovi u `README.md` i spisak izmena u `docs/izmene.md`.
2. Grane `mac` i `windows` na isti commit, pa sačekati `mac-rezultati` i `windows-rezultati`.
3. `main` na isti commit i oznaka `vX.Y.Z`. `objava.yml` sam pravi fajlove i probno izdanje; ručno
   napravljeno izdanje sa istom oznakom ruši objavu.
4. Fajlovi se pojavljuju jedan po jedan, pa ih proveravati sa `SHA256SUMS.txt` tek kad su svi tu.
5. Posle probe sa pravom karticom isključiti „Set as a pre-release“.

## Mapa projekta

`graphify-out/` (nije na GitHub-u) sadrži mrežu veza: `graph.html` za pregled, `GRAPH_REPORT.md` za
sažetak. Posle izmena koda se osvežava sa `graphify update .`, a pitanja se postavljaju sa
`graphify query "..."`.
