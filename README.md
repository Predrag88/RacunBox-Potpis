# RačunBox Potpis

**Lična karta, ePorezi, eUprava i potpis PDF-a na Windows-u, macOS-u i Linuxu.**

Besplatan program za računar koji čita srpsku ličnu kartu, potpisuje PDF dokumente i omogućava
prijavu na ePoreze i eUpravu elektronskim sertifikatom sa lične karte. Napravljen je za ljude kojima
zvanični programi ne rade na njihovom sistemu ili su im previše komplikovani za podešavanje.

> RačunBox Potpis nije zvanična aplikacija državnih organa. Čelik, SmartBox, ePorezi i eUprava su
> nazivi njihovih programa i portala.

![Početni ekran](docs/pocetna.png)

## Šta radi

| | |
|---|---|
| **Čitanje kartice** | Prikazuje podatke sa lične karte, saobraćajne dozvole i zdravstvene knjižice. Mogu da se kopiraju, sačuvaju i odštampaju. |
| **Potpis PDF-a** | Potpisuje jedan ili više dokumenata uz jedan unos PIN-a. Vidljivu oznaku postavljate gde želite na strani. Sadrži sve podatke iz sertifikata, kao u Adobe Reader-u. |
| **Vremenski žig** | Po želji, nezavisan server potvrđuje kada je dokument potpisan. |
| **Provera potpisa** | Pokazuje ko je potpisao PDF i da li je menjan posle toga. Kartica nije potrebna. |
| **ePorezi** | Prijava sertifikatom bez instaliranja SmartBox-a. |
| **eUprava** | Prijava i registracija eID naloga sertifikatom. Browser se podešava sam. |
| **Promena PIN-a** | Menja PIN lične karte. |

Iz programa se otvaraju i [racunbox.rs](https://racunbox.rs), za izdavanje računa i faktura, i
[sajti.rs](https://sajti.rs), za pravljenje sajta. Za rad sa ličnom kartom nalog nije potreban.

![Prijava na eUpravu](docs/euprava.png)

## Šta je potrebno

- Windows 10 ili 11 (64-bitni), macOS 13 ili noviji, Ubuntu 24.04 ili Fedora 44
- čitač kontaktnih kartica (CCID) i lična karta sa čipom
- za potpis, ePoreze i eUpravu: **sertifikat upisan na ličnu kartu** i PIN iz koverte
- za eUpravu na macOS-u: Safari, Chrome, Edge ili Firefox
- za eUpravu na Windows-u: Chrome ili Edge; Firefox je samo rezerva
- za eUpravu na Linuxu: Chrome ili srodan browser, ili Firefox; Snap i Flatpak verzije nisu podržane

Za samo čitanje podataka sertifikat nije potreban. Sertifikati Pošte, Halcoma, Privredne komore i
drugih izdavalaca nisu podržani. 32-bitni Windows i Windows 7 i 8 nisu podržani.

**Kako se dobija sertifikat:** MUP ga upisuje besplatno, u policijskoj stanici koja izdaje
sertifikate. Zahtev se podnosi lično, a termin može da se zakaže preko eUprave.
Više na [sajtu MUP-a](http://ca.mup.gov.rs/ca/ca_cyr/start/faq/).

## Instalacija

| Sistem | Fajl |
|---|---|
| **Windows** 10 ili 11, 64-bitni | [RacunBox-Potpis-Setup-1.0.2.exe](https://github.com/Predrag88/RacunBox-Potpis/releases/download/v1.0.2/RacunBox-Potpis-Setup-1.0.2.exe) |
| **macOS** 13 ili noviji, Apple Silicon i Intel | [RacunBox-Potpis-1.0.2.dmg](https://github.com/Predrag88/RacunBox-Potpis/releases/download/v1.0.2/RacunBox-Potpis-1.0.2.dmg) |
| **Ubuntu** 24.04 | [RacunBox-Potpis-1.0.2.deb](https://github.com/Predrag88/RacunBox-Potpis/releases/download/v1.0.2/RacunBox-Potpis-1.0.2.deb) |
| **Fedora** 44 | [RacunBox-Potpis-1.0.2.rpm](https://github.com/Predrag88/RacunBox-Potpis/releases/download/v1.0.2/RacunBox-Potpis-1.0.2.rpm) |

Sve verzije su na strani [Releases](https://github.com/Predrag88/RacunBox-Potpis/releases).

Program je besplatan i nema plaćeni sertifikat za programere, pa Windows i macOS pri prvom
otvaranju prikazuju upozorenje. Preuzimajte ga samo sa ove strane.

### Windows

1. Pokrenite preuzeti fajl. Ako se pojavi plavi prozor „Windows protected your PC“, kliknite
   **More info**, pa **Run anyway**.
2. Kad Windows pita da li dozvoljavate izmene („Drajver za ličnu kartu“), kliknite
   **Yes**. Taj drajver omogućava prijavu na eUpravu u Chrome-u i Edge-u. Bez njega sve ostalo radi.
3. Na kraju se program sam otvori.

Čelik, TrustEdgeID, Java, Visual C++ i 7-Zip nisu potrebni. Ako na računaru nema Microsoft WebView2,
instalacija ga sama dodaje, za šta je potreban internet. Program se uklanja kao i svaki drugi, u
podešavanjima Windows-a.

### macOS

1. Otvorite preuzeti `.dmg` i prevucite **RačunBox Potpis** u folder **Applications**.
2. Otvorite program iz foldera Applications. macOS će prvi put odbiti da ga otvori. Kliknite **Done**.
3. Otvorite **System Settings → Privacy & Security**, siđite do poruke o programu RačunBox Potpis i
   kliknite **Open Anyway**. Potvrdite lozinkom ili otiskom prsta. Ovo se radi samo jednom.

Program mora da ostane u folderu Applications, jer macOS samo odatle pouzdano učitava dodatak preko koga
Safari i Chrome vide ličnu kartu. Ako je kartica već bila u čitaču, izvadite je i ubacite ponovo.

Na macOS-u 13 i 14 je dovoljno da na program kliknete desnim tasterom i izaberete **Open**.

### Linux

Otvorite terminal u folderu u kome je preuzeti fajl, pa pokrenite:

```
sudo apt install ./RacunBox-Potpis-1.0.2.deb   # Ubuntu
sudo dnf install ./RacunBox-Potpis-1.0.2.rpm   # Fedora
```

Program je zatim u meniju pod imenom **RačunBox Potpis**.

## Kako se koristi

**Potpis PDF-a**
1. Ubacite ličnu kartu i otvorite „Potpis PDF-a“.
2. Izaberite jedan ili više dokumenata i postavite oznaku. Ako ne želite da se na strani vidi JMBG, isključite „Prikaži i JMBG“.
3. Unesite PIN. Originali ostaju isti, a potpisane kopije se čuvaju posebno.

**ePorezi**
1. Otvorite „ePorezi“, pa „Otvori ePoreze“ i „Uključi i otvori ePoreze“.
2. Na portalu izaberite „SmartBox“, a ne eID nalog.
3. Izaberite Ministarstvo unutrašnjih poslova i unesite PIN. Program ostavite otvoren dok radite.

**eUprava**
1. Otvorite „eUprava“. Ako nemate eID nalog, prvo kliknite „Registruj nalog“.
2. Kliknite „Prijavi se“ i na portalu izaberite prijavu kvalifikovanim sertifikatom.
3. Izaberite sertifikat čiji se naziv završava sa „Auth“ i unesite PIN.

> **Ako niste sigurni u PIN, nemojte da pogađate.** Posle 3 pogrešna pokušaja kartica se blokira, a
> zahtev za deblokadu se podnosi lično u policijskoj stanici.

## Privatnost

- Podaci sa kartice ostaju na vašem računaru i u memoriji su samo dok je kartica u čitaču.
- PIN se nigde ne čuva.
- Kad uključite vremenski žig, serveru se šalje samo otisak potpisa, ne i dokument.
- Pri prijavi na ePoreze i eUpravu sertifikat se šalje tim portalima, jer se njime prijavljujete.
- **Potpisan PDF sadrži ceo sertifikat, u kome je i JMBG.** Ko dobije dokument, može da ga pročita.

## Poznata ograničenja

- Potpisan PDF ne treba ponovo čuvati, seći ni smanjivati u drugom programu. Time potpis prestaje da
  važi, čak i ako tekst nije menjan. Šaljite tačno onaj fajl koji je program sačuvao.
- Na macOS-u se pri prvoj prijavi na eUpravu u Keychain dodaju dva javna sertifikata MUP-a, da bi
  browser prepoznao karticu. Dodaju se bez ikakvog posebnog poverenja.
- Na Windows-u se pri prvoj prijavi na eUpravu ista dva sertifikata dodaju među posredne izdavaoce,
  takođe bez posebnog poverenja. Ako karticu već opslužuje drugi drajver, naš ga ne menja.
- Podrazumevani vremenski žig (DigiCert) nije kvalifikovan po srpskom zakonu. Može da se unese i
  drugi pružalac.
- Na macOS-u ePorezi ne rade u Safari-ju, pa ih program otvara u Chrome-u, Firefox-u, Edge-u ili
  Brave-u. Jedan od njih treba da bude instaliran.
- Ako macOS ne prihvati dodatak za karticu, program za eUpravu otvara Firefox. Kad se Firefox otvara
  prvi put, sistem može da pita da li to želite. Kliknite **Open**.
- Provera potpisa prepoznaje sertifikate MUP-a sa novijih ličnih karata i ne proverava opoziv.

## Pomoć

Najčešći problemi su objašnjeni u samom programu, na strani „Pomoć“. Za ostalo pišite na
podrska@racunbox.rs ili otvorite [prijavu na GitHub-u](https://github.com/Predrag88/RacunBox-Potpis/issues).

**Nikad ne šaljite PIN, sliku lične karte ni potpisan dokument.** Prijave na GitHub-u su javne.

## Za programere

Program je napisan u jeziku Go, sa Wails-om. Verzije za Linux i Windows se prave na Linuxu i
potreban je samo Podman, a verzija za macOS se pravi na Mac-u:

```
./build.sh          # testovi i program u bin/
./build.sh paketi   # .deb i .rpm u dist/
./build.sh windows  # instalacija za Windows u dist/
./build-mac.sh      # .dmg u dist/ (samo na Mac-u)
bin/racunbox-potpis --demo   # izmišljeni podaci, bez čitača
```

Kako je napravljen iznutra piše u [RAZVOJ.md](RAZVOJ.md).

## Licenca

Program je pod [MIT licencom](LICENSE): sme slobodno da se koristi, menja i deli, uz navođenje
licence. Imena i logotipi RačunBox i Sajti nisu obuhvaćeni licencom.

### Tuđi delovi

Čitanje kartice i zamena za SmartBox: [Baš Čelik](https://github.com/ubavic/bas-celik), Nikola
Ubavić, MIT. Interfejs: [Wails](https://wails.io), MIT. Font Liberation Sans: OFL.
Prijava: [srb-id-pkcs11](https://github.com/ubavic/srb-id-pkcs11), Unlicense.
Tekstovi licenci su u `licenses/`.
