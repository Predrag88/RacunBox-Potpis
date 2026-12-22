# RačunBox Potpis

**Lična karta, ePorezi, eUprava i potpis PDF-a na Linuxu.**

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
| **Potpis PDF-a** | Potpisuje jedan ili više dokumenata uz jedan unos PIN-a. Vidljivu oznaku postavljate gde želite na strani. |
| **Vremenski žig** | Po želji, nezavisan server potvrđuje kada je dokument potpisan. |
| **Provera potpisa** | Pokazuje ko je potpisao PDF i da li je menjan posle toga. Kartica nije potrebna. |
| **ePorezi** | Prijava sertifikatom bez instaliranja SmartBox-a. |
| **eUprava** | Prijava i registracija eID naloga sertifikatom. Browser se podešava sam. |
| **Promena PIN-a** | Menja PIN lične karte. |

Iz programa se otvaraju i [racunbox.rs](https://racunbox.rs), za izdavanje računa i faktura, i
[sajti.rs](https://sajti.rs), za pravljenje sajta. Za rad sa ličnom kartom nalog nije potreban.

![Prijava na eUpravu](docs/euprava.png)

## Šta je potrebno

- 64-bitni Linux: Ubuntu 24.04 ili Fedora 44
- čitač kontaktnih kartica (CCID) i lična karta sa čipom
- za potpis, ePoreze i eUpravu: **sertifikat upisan na ličnu kartu** i PIN iz koverte
- za eUpravu: Chrome ili srodan browser, ili Firefox; Snap i Flatpak verzije nisu podržane

Za samo čitanje podataka sertifikat nije potreban. Sertifikati Pošte, Halcoma, Privredne komore i
drugih izdavalaca nisu podržani. Program za sada postoji samo za Linux.

**Kako se dobija sertifikat:** MUP ga upisuje besplatno, u policijskoj stanici koja izdaje
sertifikate. Zahtev se podnosi lično, a termin može da se zakaže preko eUprave.
Više na [sajtu MUP-a](http://ca.mup.gov.rs/ca/ca_cyr/start/faq/).

## Instalacija

Preuzmite fajl sa strane [Releases](https://github.com/Predrag88/RacunBox-Potpis/releases), otvorite
terminal u folderu u kome je, pa pokrenite:

**Ubuntu**

```
sudo apt install ./RacunBox-Potpis-1.0.0.deb
```

**Fedora**

```
sudo dnf install ./RacunBox-Potpis-1.0.0.rpm
```

Program je zatim u meniju pod imenom **RačunBox Potpis**.

## Kako se koristi

**Potpis PDF-a**
1. Ubacite ličnu kartu i otvorite „Potpis PDF-a“.
2. Izaberite jedan ili više dokumenata i postavite oznaku.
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

- Podrazumevani vremenski žig (DigiCert) nije kvalifikovan po srpskom zakonu. Može da se unese i
  drugi pružalac.
- Provera potpisa prepoznaje sertifikate MUP-a sa novijih ličnih karata i ne proverava opoziv.

## Pomoć

Najčešći problemi su objašnjeni u samom programu, na strani „Pomoć“. Za ostalo pišite na
podrska@racunbox.rs ili otvorite [prijavu na GitHub-u](https://github.com/Predrag88/RacunBox-Potpis/issues).

**Nikad ne šaljite PIN, sliku lične karte ni potpisan dokument.** Prijave na GitHub-u su javne.

## Za programere

Program je napisan u jeziku Go, sa Wails-om i GTK-om. Za pravljenje je potreban samo Podman:

```
./build.sh          # testovi i program u bin/
./build.sh paketi   # .deb i .rpm u dist/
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
