// Drajver koji sertifikat sa lične karte predaje Windows-u, pa ga vide Chrome,
// Edge i drugi programi. Učitava ga Windows (Base Smart Card CSP/KSP) kad se
// ubaci kartica sa upisanim ATR-om. Prozor za PIN prikazuje Windows.
// Karticu samo čita i njome potpisuje: ništa ne upisuje i ne menja PIN.
#include "minidrajver.h"
#include "../../mac/kartica/kartica.h"
#include <bcrypt.h>
#include <string.h>

#define EXPORT __declspec(dllexport)
#define KEY_BITS 2048
#define KEY_BYTES 256

typedef struct {
	uint8_t key[2]; // fajl privatnog ključa na kartici
	BYTE *cert, *pub; // DER i PUBLICKEYBLOB, alocira ih pfnCspAlloc
	DWORD cert_len, pub_len;
	BYTE id[16]; // otisak sertifikata, bez podataka o vlasniku
} CONTEXT_DATA;

typedef struct {
	SCARDHANDLE card;
	LONG error; // greška veze, da Windows zna da je kartica resetovana ili izvađena
} LINK;

static SRWLOCK card_lock = SRWLOCK_INIT;

// --- Veza sa karticom

static uint16_t card_send(void *ctx, const uint8_t *cmd, size_t cmd_len, uint8_t *out, size_t *out_len) {
	LINK *link = ctx;
	size_t room = *out_len;
	DWORD protocol = 0, state, names = 0, atr = 0;
	*out_len = 0;
	link->error = SCardStatusW(link->card, NULL, &names, &state, &protocol, NULL, &atr);
	if (link->error != SCARD_S_SUCCESS) return 0;
	// T=0 ne prenosi Le uz podatke; odgovor se tada preuzima posle statusa 61xx.
	if (protocol == SCARD_PROTOCOL_T0 && cmd_len > 5 && cmd_len == (size_t)6 + cmd[4]) cmd_len--;
	BYTE answer[258 + 2];
	DWORD n = sizeof answer;
	link->error = SCardTransmit(link->card, protocol == SCARD_PROTOCOL_T0 ? SCARD_PCI_T0 : SCARD_PCI_T1, cmd, (DWORD)cmd_len, NULL, answer, &n);
	if (link->error != SCARD_S_SUCCESS) return 0;
	if (n < 2 || n - 2 > room) {
		link->error = SCARD_E_COMM_DATA_LOST;
		return 0;
	}
	memcpy(out, answer, n - 2);
	*out_len = n - 2;
	return (uint16_t)(answer[n - 2] << 8 | answer[n - 1]);
}

static DWORD link_error(const LINK *link) {
	return link->error != SCARD_S_SUCCESS ? (DWORD)link->error : (DWORD)SCARD_E_COMM_DATA_LOST;
}

// --- Pomoćne funkcije

static BOOL hash(const WCHAR *alg, const BYTE *a, DWORD a_len, const BYTE *b, DWORD b_len, BYTE *out, DWORD out_len) {
	BCRYPT_ALG_HANDLE provider;
	BCRYPT_HASH_HANDLE h = NULL;
	if (BCryptOpenAlgorithmProvider(&provider, alg, NULL, 0)) return FALSE;
	BOOL ok = !BCryptCreateHash(provider, &h, NULL, 0, NULL, 0, 0) && !BCryptHashData(h, (BYTE *)a, a_len, 0) &&
		(b_len == 0 || !BCryptHashData(h, (BYTE *)b, b_len, 0)) && !BCryptFinishHash(h, out, out_len, 0);
	if (h) BCryptDestroyHash(h);
	BCryptCloseAlgorithmProvider(provider, 0);
	return ok;
}

static const struct digest {
	const WCHAR *name;
	ALG_ID alg;
	DWORD len, oid_len;
	BYTE oid[19]; // početak strukture DigestInfo
} digests[] = {
	{BCRYPT_SHA1_ALGORITHM, CALG_SHA1, 20, 15, {0x30, 0x21, 0x30, 0x09, 0x06, 0x05, 0x2B, 0x0E, 0x03, 0x02, 0x1A, 0x05, 0x00, 0x04, 0x14}},
	{BCRYPT_SHA256_ALGORITHM, CALG_SHA_256, 32, 19, {0x30, 0x31, 0x30, 0x0D, 0x06, 0x09, 0x60, 0x86, 0x48, 0x01, 0x65, 0x03, 0x04, 0x02, 0x01, 0x05, 0x00, 0x04, 0x20}},
	{BCRYPT_SHA384_ALGORITHM, CALG_SHA_384, 48, 19, {0x30, 0x41, 0x30, 0x0D, 0x06, 0x09, 0x60, 0x86, 0x48, 0x01, 0x65, 0x03, 0x04, 0x02, 0x02, 0x05, 0x00, 0x04, 0x30}},
	{BCRYPT_SHA512_ALGORITHM, CALG_SHA_512, 64, 19, {0x30, 0x51, 0x30, 0x0D, 0x06, 0x09, 0x60, 0x86, 0x48, 0x01, 0x65, 0x03, 0x04, 0x02, 0x03, 0x05, 0x00, 0x04, 0x40}},
};

static const struct digest *find_digest(const WCHAR *name, ALG_ID alg) {
	for (size_t i = 0; i < ARRAYSIZE(digests); i++)
		if (name ? !wcscmp(name, digests[i].name) : alg == digests[i].alg) return &digests[i];
	return NULL;
}

// pad_pkcs1: d je NULL kad se podaci potpisuju bez oznake algoritma (TLS 1.0 i 1.1).
static DWORD pad_pkcs1(const struct digest *d, const BYTE *data, DWORD len, BYTE block[KEY_BYTES]) {
	DWORD oid = d ? d->oid_len : 0;
	if ((d && len != d->len) || len == 0 || len > 64) return SCARD_E_INVALID_PARAMETER;
	DWORD start = KEY_BYTES - oid - len;
	memset(block, 0xFF, start);
	block[0] = 0;
	block[1] = 1;
	block[start - 1] = 0;
	if (d) memcpy(block + start, d->oid, oid);
	memcpy(block + start + oid, data, len);
	return SCARD_S_SUCCESS;
}

// pad_pss: RFC 8017, 9.1.1. Traži ga TLS 1.3.
static DWORD pad_pss(const struct digest *d, DWORD salt_len, const BYTE *data, DWORD len, BYTE block[KEY_BYTES]) {
	BYTE salt[64], prefix[8 + 64] = {0}, mask[64], *h = block + KEY_BYTES - 1 - d->len;
	DWORD db = KEY_BYTES - 1 - d->len;
	if (len != d->len || salt_len > sizeof salt) return SCARD_E_INVALID_PARAMETER;
	if (salt_len && BCryptGenRandom(NULL, salt, salt_len, BCRYPT_USE_SYSTEM_PREFERRED_RNG)) return SCARD_F_INTERNAL_ERROR;
	memcpy(prefix + 8, data, len);
	if (!hash(d->name, prefix, 8 + len, salt, salt_len, h, d->len)) return SCARD_F_INTERNAL_ERROR;
	memset(block, 0, db);
	block[db - salt_len - 1] = 1;
	memcpy(block + db - salt_len, salt, salt_len);
	for (DWORD i = 0; i * d->len < db; i++) {
		BYTE counter[4] = {0, 0, 0, (BYTE)i};
		if (!hash(d->name, h, d->len, counter, 4, mask, d->len)) return SCARD_F_INTERNAL_ERROR;
		for (DWORD j = 0; j < d->len && i * d->len + j < db; j++) block[i * d->len + j] ^= mask[j];
	}
	block[0] &= 0x7F;
	block[KEY_BYTES - 1] = 0xBC;
	return SCARD_S_SUCCESS;
}

static DWORD give(CARD_DATA *card, const void *data, DWORD len, BYTE **out, DWORD *out_len) {
	if (!out || !out_len) return SCARD_E_INVALID_PARAMETER;
	if (!(*out = card->pfnCspAlloc(len))) return SCARD_E_NO_MEMORY;
	memcpy(*out, data, len);
	*out_len = len;
	return SCARD_S_SUCCESS;
}

// --- Sadržaj koji Windows vidi kao fajlove na kartici

static void container_name(const CONTEXT_DATA *c, WCHAR name[40]) {
	memset(name, 0, 40 * sizeof *name);
	for (int i = 0; i < 16; i++) {
		name[2 * i] = L"0123456789abcdef"[c->id[i] >> 4];
		name[2 * i + 1] = L"0123456789abcdef"[c->id[i] & 15];
	}
}

static DWORD read_virtual(CARD_DATA *card, const char *dir, const char *file, BYTE **out, DWORD *len) {
	CONTEXT_DATA *c = card->pvVendorSpecific;
	if (!c || !file) return SCARD_E_INVALID_PARAMETER;
	if (!dir || !*dir) {
		if (!_stricmp(file, "cardid")) return give(card, c->id, sizeof c->id, out, len);
		if (!_stricmp(file, "cardcf")) {
			// Nov sertifikat na istoj kartici mora da poništi ono što je Windows zapamtio.
			CARD_CACHE_FILE cache = {1, 0, *(WORD *)c->id, *(WORD *)(c->id + 2)};
			return give(card, &cache, sizeof cache, out, len);
		}
		if (!_stricmp(file, "cardapps")) return give(card, "mscp\0\0\0", 8, out, len);
		return SCARD_E_FILE_NOT_FOUND;
	}
	if (_stricmp(dir, "mscp")) return SCARD_E_DIR_NOT_FOUND;
	if (!_stricmp(file, "cmapfile")) {
		CONTAINER_MAP_RECORD map = {.bFlags = 3, .wKeyExchangeKeySizeBits = KEY_BITS}; // važeći i podrazumevani
		container_name(c, map.wszGuid);
		return give(card, &map, sizeof map, out, len);
	}
	if (!_stricmp(file, "kxc00")) return give(card, c->cert, c->cert_len, out, len);
	return SCARD_E_FILE_NOT_FOUND;
}

static DWORD WINAPI CardReadFile(CARD_DATA *card, char *dir, char *file, DWORD flags, BYTE **out, DWORD *len) {
	return !card || flags ? SCARD_E_INVALID_PARAMETER : read_virtual(card, dir, file, out, len);
}

static DWORD WINAPI CardGetFileInfo(CARD_DATA *card, char *dir, char *file, CARD_FILE_INFO *info) {
	BYTE *data;
	DWORD len;
	if (!card || !info) return SCARD_E_INVALID_PARAMETER;
	if (info->dwVersion > 1) return ERROR_REVISION_MISMATCH;
	DWORD r = read_virtual(card, dir, file, &data, &len);
	if (r != SCARD_S_SUCCESS) return r;
	card->pfnCspFree(data);
	*info = (CARD_FILE_INFO){1, len, 3}; // čitaju svi
	return SCARD_S_SUCCESS;
}

static DWORD WINAPI CardEnumFiles(CARD_DATA *card, char *dir, char **names, DWORD *len, DWORD flags) {
	static const char root[] = "cardid\0cardcf\0cardapps\0", mscp[] = "cmapfile\0kxc00\0";
	if (!card || flags) return SCARD_E_INVALID_PARAMETER;
	if (!dir || !*dir) return give(card, root, sizeof root, (BYTE **)names, len);
	if (_stricmp(dir, "mscp")) return SCARD_E_DIR_NOT_FOUND;
	return give(card, mscp, sizeof mscp, (BYTE **)names, len);
}

// --- Svojstva kartice

static DWORD WINAPI CardQueryCapabilities(CARD_DATA *card, CARD_CAPABILITIES *cap) {
	if (!card || !cap) return SCARD_E_INVALID_PARAMETER;
	if (cap->dwVersion > 1) return ERROR_REVISION_MISMATCH;
	*cap = (CARD_CAPABILITIES){1, TRUE, FALSE}; // sertifikat se predaje već raspakovan
	return SCARD_S_SUCCESS;
}

static DWORD WINAPI CardQueryFreeSpace(CARD_DATA *card, DWORD flags, CARD_FREE_SPACE_INFO *info) {
	if (!card || !info || flags) return SCARD_E_INVALID_PARAMETER;
	if (info->dwVersion > 1) return ERROR_REVISION_MISMATCH;
	*info = (CARD_FREE_SPACE_INFO){1, 0, 0, 1};
	return SCARD_S_SUCCESS;
}

static DWORD WINAPI CardQueryKeySizes(CARD_DATA *card, DWORD spec, DWORD flags, CARD_KEY_SIZES *sizes) {
	if (!card || !sizes || flags) return SCARD_E_INVALID_PARAMETER;
	if (sizes->dwVersion > 1) return ERROR_REVISION_MISMATCH;
	if (spec != AT_KEYEXCHANGE && spec != AT_SIGNATURE) return SCARD_E_UNSUPPORTED_FEATURE;
	*sizes = (CARD_KEY_SIZES){1, KEY_BITS, KEY_BITS, KEY_BITS, 0};
	return SCARD_S_SUCCESS;
}

static DWORD WINAPI CardGetContainerInfo(CARD_DATA *card, BYTE index, DWORD flags, CONTAINER_INFO *info) {
	if (!card || !card->pvVendorSpecific || !info || flags) return SCARD_E_INVALID_PARAMETER;
	if (info->dwVersion > 1) return ERROR_REVISION_MISMATCH;
	if (index) return SCARD_E_NO_KEY_CONTAINER;
	CONTEXT_DATA *c = card->pvVendorSpecific;
	*info = (CONTAINER_INFO){.dwVersion = 1};
	return give(card, c->pub, c->pub_len, &info->pbKeyExPublicKey, &info->cbKeyExPublicKey);
}

static DWORD copy_out(const void *value, DWORD size, BYTE *out, DWORD room, DWORD *len) {
	*len = size;
	if (room < size) return ERROR_INSUFFICIENT_BUFFER;
	memcpy(out, value, size);
	return SCARD_S_SUCCESS;
}

static DWORD WINAPI CardGetContainerProperty(CARD_DATA *card, BYTE index, const WCHAR *name, BYTE *out, DWORD room, DWORD *len, DWORD flags) {
	if (!card || !name || !out || !len || flags) return SCARD_E_INVALID_PARAMETER;
	if (index) return SCARD_E_NO_KEY_CONTAINER;
	if (!wcscmp(name, L"Container Info")) {
		*len = sizeof(CONTAINER_INFO);
		return room < *len ? ERROR_INSUFFICIENT_BUFFER : CardGetContainerInfo(card, index, 0, (CONTAINER_INFO *)out);
	}
	DWORD pin = ROLE_USER;
	if (!wcscmp(name, L"PIN Identifier")) return copy_out(&pin, sizeof pin, out, room, len);
	return SCARD_E_INVALID_PARAMETER;
}

static DWORD WINAPI CardGetProperty(CARD_DATA *card, const WCHAR *name, BYTE *out, DWORD room, DWORD *len, DWORD flags) {
	if (!card || !card->pvVendorSpecific || !name || !out || !len) return SCARD_E_INVALID_PARAMETER;
	CONTEXT_DATA *c = card->pvVendorSpecific;
	DWORD value;
	if (!wcscmp(name, L"Capabilities")) {
		*len = sizeof(CARD_CAPABILITIES);
		return room < *len ? ERROR_INSUFFICIENT_BUFFER : CardQueryCapabilities(card, (CARD_CAPABILITIES *)out);
	}
	if (!wcscmp(name, L"Free Space")) {
		*len = sizeof(CARD_FREE_SPACE_INFO);
		return room < *len ? ERROR_INSUFFICIENT_BUFFER : CardQueryFreeSpace(card, 0, (CARD_FREE_SPACE_INFO *)out);
	}
	if (!wcscmp(name, L"Key Sizes")) {
		*len = sizeof(CARD_KEY_SIZES);
		return room < *len ? ERROR_INSUFFICIENT_BUFFER : CardQueryKeySizes(card, flags, 0, (CARD_KEY_SIZES *)out);
	}
	if (!wcscmp(name, L"PIN Information")) {
		if (flags != ROLE_USER && flags != ROLE_EVERYONE) return SCARD_E_INVALID_PARAMETER;
		if (room >= sizeof(DWORD) && ((PIN_INFO *)out)->dwVersion > 6) return ERROR_REVISION_MISMATCH;
		// Glavni PIN kartice, koji Windows pamti dok program radi. Promena i
		// deblokada nisu dozvoljene odavde.
		PIN_INFO info = {.dwVersion = 6, .PinPurpose = 5, .PinCachePolicy = {.dwVersion = 6}};
		if (flags == ROLE_EVERYONE) {
			info.PinType = 3; // bez PIN-a
			info.PinPurpose = 0;
			info.PinCachePolicy.PinCachePolicyType = 2;
		}
		return copy_out(&info, sizeof info, out, room, len);
	}
	if (flags && wcscmp(name, L"PIN Strength Verify")) return SCARD_E_INVALID_PARAMETER;
	if (!wcscmp(name, L"Card Identifier") || !wcscmp(name, L"Card Serial Number")) return copy_out(c->id, sizeof c->id, out, room, len);
	if (!wcscmp(name, L"Read Only Mode")) value = TRUE;
	else if (!wcscmp(name, L"Supports Windows x.509 Enrollment")) value = FALSE;
	else if (!wcscmp(name, L"Cache Mode")) value = 3; // sve je već u memoriji drajvera
	else if (!wcscmp(name, L"PIN List")) value = 1 << ROLE_USER;
	else if (!wcscmp(name, L"PIN Strength Verify") && flags == ROLE_USER) value = 1; // PIN kao tekst
	else return SCARD_E_INVALID_PARAMETER;
	return copy_out(&value, sizeof value, out, room, len);
}

static DWORD WINAPI CardSetProperty(CARD_DATA *card, const WCHAR *name, BYTE *data, DWORD len, DWORD flags) {
	(void)data, (void)len, (void)flags;
	if (!card || !name) return SCARD_E_INVALID_PARAMETER;
	// Prozor i natpis bi trebali samo za unos PIN-a na čitaču sa tastaturom.
	if (!wcscmp(name, L"Parent Window") || !wcscmp(name, L"PIN Context String")) return SCARD_S_SUCCESS;
	return SCARD_E_UNSUPPORTED_FEATURE;
}

// --- PIN i potpis

static DWORD verify_pin(CARD_DATA *card, const BYTE *data, DWORD len, DWORD *left) {
	char pin[9] = {0};
	if (left) *left = CARD_UNKNOWN;
	if (!data) return SCARD_E_INVALID_PARAMETER;
	while (len && !data[len - 1]) len--;
	if (len < sizeof pin) memcpy(pin, data, len);
	// Neispravan oblik se ne šalje kartici, pa ne troši pokušaj.
	if (len >= sizeof pin || strlen(pin) != len || !rb_pin_ok(pin)) {
		SecureZeroMemory(pin, sizeof pin);
		return SCARD_W_WRONG_CHV;
	}
	LINK link = {.card = card->hScard};
	AcquireSRWLockExclusive(&card_lock);
	uint16_t sw = rb_select(card_send, &link) ? rb_verify(card_send, &link, pin) : 0;
	ReleaseSRWLockExclusive(&card_lock);
	SecureZeroMemory(pin, sizeof pin);
	if (sw == 0x9000) return SCARD_S_SUCCESS;
	if (sw == 0x6983 || sw == 0x63C0) {
		if (left) *left = 0;
		return SCARD_W_CHV_BLOCKED;
	}
	if ((sw & 0xFFF0) == 0x63C0) {
		if (left) *left = sw & 15;
		return SCARD_W_WRONG_CHV;
	}
	return sw ? (DWORD)SCARD_F_INTERNAL_ERROR : link_error(&link);
}

static DWORD WINAPI CardAuthenticatePin(CARD_DATA *card, WCHAR *user, BYTE *pin, DWORD len, DWORD *left) {
	if (!card || !user || _wcsicmp(user, L"user")) return SCARD_E_INVALID_PARAMETER;
	return verify_pin(card, pin, len, left);
}

static DWORD WINAPI CardAuthenticateEx(CARD_DATA *card, DWORD role, DWORD flags, BYTE *pin, DWORD len, BYTE **session, DWORD *session_len, DWORD *left) {
	if (session) *session = NULL;
	if (session_len) *session_len = 0;
	if (!card || role != ROLE_USER) return SCARD_E_INVALID_PARAMETER;
	if (flags & 0x30000000) return SCARD_E_UNSUPPORTED_FEATURE; // zamenski PIN za sesiju
	return verify_pin(card, pin, len, left);
}

static DWORD WINAPI CardSignData(CARD_DATA *card, CARD_SIGNING_INFO *info) {
	BYTE block[KEY_BYTES], sig[KEY_BYTES];
	if (!card || !card->pvVendorSpecific || !info || !info->pbData) return SCARD_E_INVALID_PARAMETER;
	if (info->dwVersion != 1 && info->dwVersion != 2) return ERROR_REVISION_MISMATCH;
	if (info->bContainerIndex) return SCARD_E_NO_KEY_CONTAINER;
	if (info->dwKeySpec != AT_KEYEXCHANGE && info->dwKeySpec != AT_SIGNATURE) return SCARD_E_INVALID_PARAMETER;
	const struct digest *d;
	DWORD r;
	if (!(info->dwSigningFlags & CARD_PADDING_INFO_PRESENT)) {
		BOOL plain = !info->aiHashAlg || info->aiHashAlg == CALG_SSL3_SHAMD5 || (info->dwSigningFlags & CRYPT_NOHASHOID);
		d = plain ? NULL : find_digest(NULL, info->aiHashAlg);
		r = plain || d ? pad_pkcs1(d, info->pbData, info->cbData, block) : (DWORD)SCARD_E_UNSUPPORTED_FEATURE;
	} else if (info->dwVersion < 2 || !info->pPaddingInfo) {
		return SCARD_E_INVALID_PARAMETER;
	} else if (info->dwPaddingType == CARD_PADDING_PKCS1) {
		const WCHAR *name = ((BCRYPT_PKCS1_PADDING_INFO *)info->pPaddingInfo)->pszAlgId;
		d = name ? find_digest(name, 0) : NULL;
		r = !name || d ? pad_pkcs1(d, info->pbData, info->cbData, block) : (DWORD)SCARD_E_UNSUPPORTED_FEATURE;
	} else if (info->dwPaddingType == CARD_PADDING_PSS) {
		BCRYPT_PSS_PADDING_INFO *pss = info->pPaddingInfo;
		d = pss->pszAlgId ? find_digest(pss->pszAlgId, 0) : NULL;
		r = d ? pad_pss(d, pss->cbSalt, info->pbData, info->cbData, block) : (DWORD)SCARD_E_UNSUPPORTED_FEATURE;
	} else {
		return SCARD_E_UNSUPPORTED_FEATURE;
	}
	if (r != SCARD_S_SUCCESS) return r;
	info->cbSignedData = KEY_BYTES;
	if (info->dwSigningFlags & CARD_BUFFER_SIZE_ONLY) return SCARD_S_SUCCESS;

	CONTEXT_DATA *c = card->pvVendorSpecific;
	LINK link = {.card = card->hScard};
	AcquireSRWLockExclusive(&card_lock);
	uint16_t sw = rb_sign(card_send, &link, c->key, block, sig);
	ReleaseSRWLockExclusive(&card_lock);
	if (sw == 0) return link_error(&link);
	// Aplet nije izabran ili PIN nije unet: Windows tada ponovo traži PIN.
	if (sw != 0x9000) return SCARD_W_SECURITY_VIOLATION;
	for (int i = 0; i < KEY_BYTES / 2; i++) { // Windows očekuje obrnut redosled bajtova
		BYTE b = sig[i];
		sig[i] = sig[KEY_BYTES - 1 - i];
		sig[KEY_BYTES - 1 - i] = b;
	}
	return give(card, sig, KEY_BYTES, &info->pbSignedData, &info->cbSignedData);
}

// --- Ono što lična karta ne dozvoljava ili nije potrebno za prijavu

#define NO return SCARD_E_UNSUPPORTED_FEATURE
#pragma GCC diagnostic push
#pragma GCC diagnostic ignored "-Wunused-parameter"
// Posle ovog odgovora Windows sam resetuje karticu, pa PIN ne ostaje otključan.
static DWORD WINAPI CardDeauthenticate(CARD_DATA *c, WCHAR *user, DWORD flags) { NO; }
static DWORD WINAPI CardDeauthenticateEx(CARD_DATA *c, DWORD pins, DWORD flags) { NO; }
static DWORD WINAPI CardDeleteContainer(CARD_DATA *c, BYTE i, DWORD r) { NO; }
static DWORD WINAPI CardCreateContainer(CARD_DATA *c, BYTE i, DWORD f, DWORD s, DWORD n, BYTE *k) { NO; }
static DWORD WINAPI CardGetChallenge(CARD_DATA *c, BYTE **d, DWORD *n) { NO; }
static DWORD WINAPI CardGetChallengeEx(CARD_DATA *c, DWORD p, BYTE **d, DWORD *n, DWORD f) { NO; }
static DWORD WINAPI CardAuthenticateChallenge(CARD_DATA *c, BYTE *d, DWORD n, DWORD *l) { NO; }
static DWORD WINAPI CardUnblockPin(CARD_DATA *c, WCHAR *u, BYTE *a, DWORD an, BYTE *p, DWORD pn, DWORD r, DWORD f) { NO; }
static DWORD WINAPI CardChangeAuthenticator(CARD_DATA *c, WCHAR *u, BYTE *a, DWORD an, BYTE *p, DWORD pn, DWORD r, DWORD f, DWORD *l) { NO; }
static DWORD WINAPI CardChangeAuthenticatorEx(CARD_DATA *c, DWORD f, DWORD i, BYTE *a, DWORD an, DWORD t, BYTE *p, DWORD pn, DWORD r, DWORD *l) { NO; }
static DWORD WINAPI CardCreateDirectory(CARD_DATA *c, char *d, int a) { NO; }
static DWORD WINAPI CardDeleteDirectory(CARD_DATA *c, char *d) { NO; }
static DWORD WINAPI CardCreateFile(CARD_DATA *c, char *d, char *f, DWORD n, int a) { NO; }
static DWORD WINAPI CardWriteFile(CARD_DATA *c, char *d, char *f, DWORD g, BYTE *b, DWORD n) { NO; }
static DWORD WINAPI CardDeleteFile(CARD_DATA *c, char *d, char *f, DWORD g) { NO; }
static DWORD WINAPI CardRSADecrypt(CARD_DATA *c, void *i) { NO; }
static DWORD WINAPI CardConstructDHAgreement(CARD_DATA *c, void *i) { NO; }
static DWORD WINAPI CardDeriveKey(CARD_DATA *c, void *i) { NO; }
static DWORD WINAPI CardDestroyDHAgreement(CARD_DATA *c, BYTE i, DWORD f) { NO; }
static DWORD WINAPI CardSetContainerProperty(CARD_DATA *c, BYTE i, const WCHAR *n, BYTE *d, DWORD l, DWORD f) { NO; }
#pragma GCC diagnostic pop

// --- Otvaranje i zatvaranje

static DWORD WINAPI CardDeleteContext(CARD_DATA *card) {
	if (!card) return SCARD_E_INVALID_PARAMETER;
	CONTEXT_DATA *c = card->pvVendorSpecific;
	if (c) {
		if (c->cert) card->pfnCspFree(c->cert);
		if (c->pub) card->pfnCspFree(c->pub);
		card->pfnCspFree(c);
		card->pvVendorSpecific = NULL;
	}
	return SCARD_S_SUCCESS;
}

// use_cert uzima sertifikat za prijavu („Auth“). „Sign“ je za dokumente.
static BOOL use_cert(CARD_DATA *card, CONTEXT_DATA *c, const rb_key *key) {
	PCCERT_CONTEXT cert = CertCreateCertificateContext(X509_ASN_ENCODING, key->cert, (DWORD)key->cert_len);
	if (!cert) return FALSE;
	BYTE usage[2] = {0}, digest[32];
	CRYPT_BIT_BLOB *bits = &cert->pCertInfo->SubjectPublicKeyInfo.PublicKey;
	BOOL ok = CertGetIntendedKeyUsage(X509_ASN_ENCODING, cert->pCertInfo, usage, sizeof usage) && (usage[0] & CERT_DIGITAL_SIGNATURE_KEY_USAGE);
	ok = ok && CryptDecodeObject(X509_ASN_ENCODING, RSA_CSP_PUBLICKEYBLOB, bits->pbData, bits->cbData, 0, NULL, &c->pub_len);
	ok = ok && (c->pub = card->pfnCspAlloc(c->pub_len));
	ok = ok && CryptDecodeObject(X509_ASN_ENCODING, RSA_CSP_PUBLICKEYBLOB, bits->pbData, bits->cbData, 0, c->pub, &c->pub_len);
	ok = ok && c->pub_len >= sizeof(BLOBHEADER) + sizeof(RSAPUBKEY) && ((RSAPUBKEY *)(c->pub + sizeof(BLOBHEADER)))->bitlen == KEY_BITS;
	ok = ok && hash(BCRYPT_SHA256_ALGORITHM, key->cert, (DWORD)key->cert_len, NULL, 0, digest, sizeof digest);
	ok = ok && give(card, key->cert, (DWORD)key->cert_len, &c->cert, &c->cert_len) == SCARD_S_SUCCESS;
	CertFreeCertificateContext(cert);
	if (ok) {
		((BLOBHEADER *)c->pub)->aiKeyAlg = CALG_RSA_KEYX;
		memcpy(c->id, digest, sizeof c->id);
		memcpy(c->key, key->key, sizeof c->key);
	} else if (c->pub) {
		card->pfnCspFree(c->pub);
		c->pub = NULL;
	}
	return ok;
}

EXPORT DWORD WINAPI CardAcquireContext(CARD_DATA *card, DWORD flags) {
	if (!card) return SCARD_E_INVALID_PARAMETER;
	if (flags) return flags == 1 ? SCARD_E_UNSUPPORTED_FEATURE : SCARD_E_INVALID_PARAMETER;
	if (!card->hSCardCtx || !card->hScard) return SCARD_E_INVALID_HANDLE;
	if (!card->pbAtr || !card->pwszCardName || !card->pfnCspAlloc || !card->pfnCspReAlloc || !card->pfnCspFree) return SCARD_E_INVALID_PARAMETER;
	if (card->dwVersion < 4) return ERROR_REVISION_MISMATCH;

	CONTEXT_DATA *c = card->pfnCspAlloc(sizeof *c);
	if (!c) return SCARD_E_NO_MEMORY;
	memset(c, 0, sizeof *c);
	card->pvVendorSpecific = c;
	LINK link = {.card = card->hScard};
	rb_key keys[RB_MAX_KEYS];
	AcquireSRWLockExclusive(&card_lock);
	int count = rb_select(card_send, &link) ? rb_load(card_send, &link, keys) : -1;
	ReleaseSRWLockExclusive(&card_lock);
	for (int i = 0; i < count && !c->cert; i++) use_cert(card, c, &keys[i]);
	if (count > 0) rb_free(keys, count);
	if (!c->cert) { // zdravstvena knjižica ima isti ATR, a neke lične karte nemaju sertifikat
		CardDeleteContext(card);
		return link.error != SCARD_S_SUCCESS ? (DWORD)link.error : (DWORD)SCARD_E_UNKNOWN_CARD;
	}

	if (card->dwVersion > CARD_VERSION) card->dwVersion = CARD_VERSION;
#define SET(name) card->pfn##name = name
	SET(CardDeleteContext); SET(CardQueryCapabilities); SET(CardDeleteContainer); SET(CardCreateContainer);
	SET(CardGetContainerInfo); SET(CardAuthenticatePin); SET(CardGetChallenge); SET(CardAuthenticateChallenge);
	SET(CardUnblockPin); SET(CardChangeAuthenticator); SET(CardDeauthenticate); SET(CardCreateDirectory);
	SET(CardDeleteDirectory); SET(CardCreateFile); SET(CardReadFile); SET(CardWriteFile); SET(CardDeleteFile);
	SET(CardEnumFiles); SET(CardGetFileInfo); SET(CardQueryFreeSpace); SET(CardQueryKeySizes); SET(CardSignData);
	SET(CardRSADecrypt); SET(CardConstructDHAgreement);
	card->pvUnused3 = card->pvUnused4 = NULL;
	if (card->dwVersion >= 5) {
		SET(CardDeriveKey); SET(CardDestroyDHAgreement);
	}
	if (card->dwVersion >= 6) {
		SET(CardGetChallengeEx); SET(CardAuthenticateEx); SET(CardChangeAuthenticatorEx); SET(CardDeauthenticateEx);
		SET(CardGetContainerProperty); SET(CardSetContainerProperty); SET(CardGetProperty); SET(CardSetProperty);
	}
	return SCARD_S_SUCCESS;
}

// --- Upis u Windows (regsvr32, kao administrator)

#define CARDS L"SOFTWARE\\Microsoft\\Cryptography\\Calais\\SmartCards"
#define CARD_NAME L"RacunBox licna karta "

static const struct { DWORD len; BYTE atr[25]; } atrs[] = {
	{25, {0x3B, 0xFF, 0x94, 0x00, 0x00, 0x81, 0x31, 0x80, 0x43, 0x80, 0x31, 0x80, 0x65, 0xB0, 0x85, 0x02, 0x01, 0xF3, 0x12, 0x0F, 0xFF, 0x82, 0x90, 0x00, 0x79}},
	{19, {0x3B, 0xF9, 0x96, 0x00, 0x00, 0x80, 0x31, 0xFE, 0x45, 0x53, 0x43, 0x45, 0x37, 0x20, 0x47, 0x43, 0x4E, 0x33, 0x5E}},
	{22, {0x3B, 0x9E, 0x96, 0x80, 0x31, 0xFE, 0x45, 0x53, 0x43, 0x45, 0x20, 0x38, 0x2E, 0x30, 0x2D, 0x43, 0x31, 0x56, 0x30, 0x0D, 0x0A, 0x6F}},
	{22, {0x3B, 0x9E, 0x96, 0x80, 0x31, 0xFE, 0x45, 0x53, 0x43, 0x45, 0x20, 0x38, 0x2E, 0x30, 0x2D, 0x43, 0x32, 0x56, 0x30, 0x0D, 0x0A, 0x6C}},
};

// other_driver: karticu već opslužuje drugi drajver (npr. MUP-ov), pa se ne dira.
static BOOL other_driver(HKEY cards, const BYTE *atr, DWORD atr_len) {
	WCHAR name[256];
	for (DWORD i = 0, n = ARRAYSIZE(name); RegEnumKeyExW(cards, i, name, &n, NULL, NULL, NULL, NULL) != ERROR_NO_MORE_ITEMS; i++, n = ARRAYSIZE(name)) {
		if (!wcsncmp(name, CARD_NAME, wcslen(CARD_NAME))) continue;
		BYTE have[36], mask[36];
		WCHAR provider[256];
		DWORD have_len = sizeof have, mask_len = sizeof mask, provider_len = sizeof provider;
		if (RegGetValueW(cards, name, L"ATR", RRF_RT_REG_BINARY, NULL, have, &have_len) || have_len != atr_len) continue;
		if (RegGetValueW(cards, name, L"Crypto Provider", RRF_RT_REG_SZ, NULL, provider, &provider_len)) continue;
		if (RegGetValueW(cards, name, L"ATRMask", RRF_RT_REG_BINARY, NULL, mask, &mask_len) || mask_len != atr_len) memset(mask, 0xFF, sizeof mask);
		BOOL same = TRUE;
		for (DWORD j = 0; j < atr_len; j++) same = same && (atr[j] & mask[j]) == (have[j] & mask[j]);
		if (same) return TRUE;
	}
	return FALSE;
}

EXPORT HRESULT WINAPI DllUnregisterServer(void) {
	HKEY cards;
	LONG r = RegOpenKeyExW(HKEY_LOCAL_MACHINE, CARDS, 0, KEY_ALL_ACCESS, &cards);
	if (r == ERROR_FILE_NOT_FOUND) return S_OK;
	if (r) return HRESULT_FROM_WIN32(r);
	for (size_t i = 0; i < ARRAYSIZE(atrs); i++) {
		WCHAR name[] = CARD_NAME L"1";
		name[ARRAYSIZE(name) - 2] = (WCHAR)(L'1' + i);
		LONG e = RegDeleteTreeW(cards, name);
		if (e && e != ERROR_FILE_NOT_FOUND) r = e;
	}
	RegCloseKey(cards);
	return HRESULT_FROM_WIN32(r);
}

EXPORT HRESULT WINAPI DllRegisterServer(void) {
	static const WCHAR csp[] = L"Microsoft Base Smart Card Crypto Provider", ksp[] = L"Microsoft Smart Card Key Storage Provider";
	WCHAR path[MAX_PATH];
	HMODULE self;
	HKEY cards;
	if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS | GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, (const WCHAR *)&atrs, &self)) return E_FAIL;
	DWORD n = GetModuleFileNameW(self, path, ARRAYSIZE(path));
	if (n == 0 || n >= ARRAYSIZE(path)) return E_FAIL;
	LONG r = RegCreateKeyExW(HKEY_LOCAL_MACHINE, CARDS, 0, NULL, 0, KEY_ALL_ACCESS, NULL, &cards, NULL);
	if (r) return HRESULT_FROM_WIN32(r);
	for (size_t i = 0; i < ARRAYSIZE(atrs) && !r; i++) {
		if (other_driver(cards, atrs[i].atr, atrs[i].len)) continue;
		WCHAR name[] = CARD_NAME L"1";
		BYTE mask[sizeof atrs[i].atr];
		memset(mask, 0xFF, sizeof mask);
		name[ARRAYSIZE(name) - 2] = (WCHAR)(L'1' + i);
		r = RegSetKeyValueW(cards, name, L"ATR", REG_BINARY, atrs[i].atr, atrs[i].len);
		if (!r) r = RegSetKeyValueW(cards, name, L"ATRMask", REG_BINARY, mask, atrs[i].len);
		if (!r) r = RegSetKeyValueW(cards, name, L"Crypto Provider", REG_SZ, csp, sizeof csp);
		if (!r) r = RegSetKeyValueW(cards, name, L"Smart Card Key Storage Provider", REG_SZ, ksp, sizeof ksp);
		if (!r) r = RegSetKeyValueW(cards, name, L"80000001", REG_SZ, path, (n + 1) * sizeof *path);
	}
	RegCloseKey(cards);
	return HRESULT_FROM_WIN32(r);
}
