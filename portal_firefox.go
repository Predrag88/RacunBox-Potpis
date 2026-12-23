//go:build darwin || windows

package main

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Prazna NSS baza sa sertifikatima MUP-a, bez ikakvog poverenja (",,"). Služi
// samo da Firefox poveže sertifikat sa kartice sa izdavaocem.
//
//go:embed module/firefox/cert9.db module/firefox/key4.db
var firefoxDB embed.FS

// Privremeni profil ne prikazuje uvodne strane i ne šalje statistiku.
const firefoxPrefs = `user_pref("browser.aboutwelcome.enabled", false);
user_pref("browser.preonboarding.enabled", false);
user_pref("browser.shell.checkDefaultBrowser", false);
user_pref("browser.startup.homepage_override.mstone", "ignore");
user_pref("datareporting.policy.dataSubmissionEnabled", false);
user_pref("security.default_personal_cert", "Ask Every Time");
user_pref("security.osclientcerts.autoload", false);
user_pref("signon.rememberSignons", false);
`

// NSS sam dopunjava putanje za prvi, ugrađeni modul.
const nssInternal = `library=
name=NSS Internal PKCS #11 Module
parameters=configdir='sql:%s' certPrefix='' keyPrefix='' secmod='secmod.db' flags=optimizeSpace updatedir='' updateCertPrefix='' updateKeyPrefix='' updateid='' updateTokenDescription=''
NSS=Flags=internal,critical trustOrder=75 cipherOrder=100 slotParams=(1={slotFlags=[ECC,RSA,DSA,DH,RC2,RC4,DES,RANDOM,SHA1,MD5,MD2,SSL,TLS,AES,Camellia,SEED,SHA256,SHA512] askpw=any timeout=30})

`

// preparePortal: drugi browseri na Mac-u i Windows-u ne koriste PKCS#11 module,
// pa je za eUpravu potreban Firefox. Podešava se samo privremeni profil.
func preparePortal(*browserSetup) (bool, error) {
	if findFirefox() == "" {
		return false, errors.New("Za eUpravu je potreban Firefox, jer drugi browseri ne vide karticu. Instalirajte ga sa mozilla.org/firefox, pa pokušajte ponovo.")
	}
	_, err := installModule()
	return false, err
}

func openClean(url string) bool {
	cache, err := os.UserCacheDir()
	if err != nil {
		return false
	}
	setup, err := newBrowserSetup()
	if err != nil {
		return false
	}
	firefox := findFirefox()
	if firefox == "" {
		return false
	}
	return startClean(filepath.Join(cache, "racunbox-karta", "euprava"), func(profile string) (*exec.Cmd, error) {
		return firefoxCommand(firefox, profile, url), writeFirefoxProfile(profile, setup)
	})
}

func writeFirefoxProfile(dir string, setup *browserSetup) error {
	files := map[string][]byte{
		"user.js":    []byte(firefoxPrefs),
		"pkcs11.txt": []byte(fmt.Sprintf(nssInternal, filepath.ToSlash(dir)) + setup.moduleBlock()),
	}
	var errs []error
	for _, name := range []string{"cert9.db", "key4.db"} {
		data, err := firefoxDB.ReadFile("module/firefox/" + name)
		files[name] = data
		errs = append(errs, err)
	}
	for name, data := range files {
		errs = append(errs, os.WriteFile(filepath.Join(dir, name), data, 0o600))
	}
	return errors.Join(errs...)
}
