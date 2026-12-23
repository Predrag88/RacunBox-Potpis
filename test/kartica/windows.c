// Prolazi kroz drajver za Windows onako kako ga poziva Windows, na simuliranoj
// kartici. Blokovi za potpis idu u fajlove, a test/kartica.sh ih proverava.
#include "lazna.h"
#include <windows.h>
#include <winscard.h>
#include <stdio.h>
static DWORD protokol = SCARD_PROTOCOL_T1;
static LONG kvar;
static LONG WINAPI lazni_status(SCARDHANDLE h, LPWSTR a, LPDWORD b, LPDWORD c, LPDWORD p, LPBYTE d, LPDWORD e) {
	(void)h, (void)a, (void)b, (void)c, (void)d, (void)e;
	*p = protokol;
	return kvar;
}
static LONG WINAPI lazni_transmit(SCARDHANDLE h, LPCSCARD_IO_REQUEST pci, LPCBYTE cmd, DWORD n, LPSCARD_IO_REQUEST r, LPBYTE out, LPDWORD out_len) {
	(void)h, (void)pci, (void)r;
	uint8_t puna[261];
	size_t len = *out_len - 2;
	memcpy(puna, cmd, n);
	if (protokol == SCARD_PROTOCOL_T0 && n > 5) { // Le ne sme da ide uz podatke
		if (n != (DWORD)5 + cmd[4]) { printf("T=0: pogresna duzina\n"); exit(1); }
		if (cmd[1] == 0xA4 || cmd[1] == 0x2A) puna[n++] = 0xFF;
	}
	uint16_t sw = lazna_send(0, puna, n, out, &len);
	out[len] = sw >> 8, out[len + 1] = sw & 0xFF;
	*out_len = len + 2;
	return SCARD_S_SUCCESS;
}
#define SCardStatusW lazni_status
#define SCardTransmit lazni_transmit
#include "../../packaging/windows/kartica/minidrajver.c"

#define CHECK(x) do { if (!(x)) { printf("red %d: %s\n", __LINE__, #x); exit(1); } } while (0)
static int zauzeto;
static void *WINAPI uzmi(SIZE_T n) { zauzeto++; return malloc(n); }
static void *WINAPI promeni(void *p, SIZE_T n) { return realloc(p, n); }
static void WINAPI vrati(void *p) { zauzeto--; free(p); }

static void upisi(const char *dir, const char *ime, const BYTE *d, DWORD n, BOOL obrni) {
	char put[1024];
	snprintf(put, sizeof put, "%s/%s", dir, ime);
	FILE *f = fopen(put, "wb");
	CHECK(f);
	for (DWORD i = 0; i < n; i++) fputc(d[obrni ? n - 1 - i : i], f);
	fclose(f);
}

int main(int argc, char **argv) {
	CHECK(argc == 3); // SERT.der FOLDER
	BYTE atr[] = {0x3B, 0x9E, 0x96}, otisak[64];
	FILE *f = fopen(argv[1], "rb");
	BYTE der[8192];
	DWORD der_len = fread(der, 1, sizeof der, f);
	fclose(f);
	lazna_napravi("", argv[1]);
	for (int krug = 0; krug < 4; krug++) {
		protokol = krug & 1 ? SCARD_PROTOCOL_T0 : SCARD_PROTOCOL_T1;
		lazna_delovi = krug >> 1;
		lazna_reset();
		lazna_provere = lazna_pogresno = 0;
		CARD_DATA k = {.dwVersion = 7, .pbAtr = atr, .cbAtr = 3, .pwszCardName = L"proba", .pfnCspAlloc = uzmi, .pfnCspReAlloc = promeni, .pfnCspFree = vrati, .hSCardCtx = 1, .hScard = 1};
		CHECK(CardAcquireContext(&k, 0) == 0 && k.dwVersion == 6);
		BYTE *d;
		DWORD n, left;
		CHECK(!k.pfnCardReadFile(&k, "mscp", "kxc00", 0, &d, &n) && n == der_len && !memcmp(d, der, n)); vrati(d);
		CHECK(!k.pfnCardReadFile(&k, "mscp", "cmapfile", 0, &d, &n) && n == 86 && d[80] == 3 && *(WORD *)(d + 84) == 2048); vrati(d);
		CHECK(!k.pfnCardReadFile(&k, NULL, "cardid", 0, &d, &n) && n == 16); vrati(d);
		CHECK(!k.pfnCardReadFile(&k, NULL, "cardcf", 0, &d, &n) && n == 6); vrati(d);
		CHECK(k.pfnCardReadFile(&k, "mscp", "msroots", 0, &d, &n) == SCARD_E_FILE_NOT_FOUND);
		CHECK(!k.pfnCardEnumFiles(&k, "mscp", (char **)&d, &n, 0) && !strcmp((char *)d + 9, "kxc00") && !d[n - 1] && !d[n - 2]); vrati(d);
		CARD_FILE_INFO fi = {1};
		CHECK(!k.pfnCardGetFileInfo(&k, "mscp", "kxc00", &fi) && fi.cbFileSize == der_len);
		CONTAINER_INFO ci = {1};
		CHECK(!k.pfnCardGetContainerProperty(&k, 0, L"Container Info", (BYTE *)&ci, sizeof ci, &n, 0) && ci.cbKeyExPublicKey == 20 + 256 && !ci.cbSigPublicKey);
		vrati(ci.pbKeyExPublicKey);
		CHECK(k.pfnCardGetContainerInfo(&k, 1, 0, &ci) == SCARD_E_NO_KEY_CONTAINER);
		PIN_INFO pi = {6};
		CHECK(!k.pfnCardGetProperty(&k, L"PIN Information", (BYTE *)&pi, sizeof pi, &n, ROLE_USER) && pi.PinPurpose == 5);
		CHECK(k.pfnCardGetProperty(&k, L"PIN List", (BYTE *)&n, 1, &left, 0) == ERROR_INSUFFICIENT_BUFFER && left == 4);

		for (int i = 0; i < 64; i++) otisak[i] = i;
		BCRYPT_PKCS1_PADDING_INFO p1 = {BCRYPT_SHA256_ALGORITHM};
		BCRYPT_PSS_PADDING_INFO pss = {BCRYPT_SHA256_ALGORITHM, 32};
		CARD_SIGNING_INFO s = {.dwVersion = 2, .dwKeySpec = AT_KEYEXCHANGE, .dwSigningFlags = CARD_PADDING_INFO_PRESENT, .pbData = otisak, .cbData = 32, .pPaddingInfo = &p1, .dwPaddingType = CARD_PADDING_PKCS1};
		CHECK(k.pfnCardSignData(&k, &s) == SCARD_W_SECURITY_VIOLATION); // bez PIN-a nema potpisa
		const char *losi[] = {"", "123", "123456789", "12a4"};
		for (int i = 0; i < 4; i++) CHECK(k.pfnCardAuthenticateEx(&k, ROLE_USER, 0, (BYTE *)losi[i], strlen(losi[i]), NULL, NULL, &left) == SCARD_W_WRONG_CHV && left == CARD_UNKNOWN);
		CHECK(lazna_provere == 0); // ništa od toga nije poslato kartici
		CHECK(k.pfnCardAuthenticateEx(&k, ROLE_USER, 0, (BYTE *)"9999", 4, NULL, NULL, &left) == SCARD_W_WRONG_CHV && left == 2 && lazna_provere == 1);
		CHECK(!k.pfnCardAuthenticateEx(&k, ROLE_USER, 0, (BYTE *)"1234", 4, NULL, NULL, &left) && lazna_provere == 2);
		CHECK(!k.pfnCardSignData(&k, &s) && s.cbSignedData == 256);
		upisi(argv[2], "pkcs1", s.pbSignedData, 256, TRUE); vrati(s.pbSignedData);
		s.pPaddingInfo = &pss, s.dwPaddingType = CARD_PADDING_PSS;
		CHECK(!k.pfnCardSignData(&k, &s));
		upisi(argv[2], "pss256", s.pbSignedData, 256, TRUE); vrati(s.pbSignedData);
		pss = (BCRYPT_PSS_PADDING_INFO){BCRYPT_SHA512_ALGORITHM, 64}, s.cbData = 64;
		CHECK(!k.pfnCardSignData(&k, &s));
		upisi(argv[2], "pss512", s.pbSignedData, 256, TRUE); vrati(s.pbSignedData);
		s = (CARD_SIGNING_INFO){.dwVersion = 1, .dwKeySpec = AT_KEYEXCHANGE, .aiHashAlg = CALG_SHA_256, .pbData = otisak, .cbData = 32};
		CHECK(!k.pfnCardSignData(&k, &s));
		upisi(argv[2], "csp", s.pbSignedData, 256, TRUE); vrati(s.pbSignedData);
		kvar = SCARD_W_RESET_CARD; // Windows mora da sazna pravi razlog
		CHECK(k.pfnCardSignData(&k, &s) == (DWORD)SCARD_W_RESET_CARD);
		CHECK(k.pfnCardAuthenticateEx(&k, ROLE_USER, 0, (BYTE *)"1234", 4, NULL, NULL, &left) == (DWORD)SCARD_W_RESET_CARD);
		kvar = 0;
		CHECK(!k.pfnCardDeleteContext(&k) && zauzeto == 0);
		upisi(argv[2], "otisak", otisak, 64, FALSE);
	}
	puts("drajver: sve provere prolaze");
	return 0;
}
