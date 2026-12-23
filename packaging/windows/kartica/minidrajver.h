// Interfejs koji Windows (Base CSP i Smart Card KSP) očekuje od drajvera za
// karticu, verzije 4 do 6. Zaglavlje iz mingw-a staje na verziji 5 i ima pogrešne
// vrednosti CARD_PADDING_*, pa se ovde navodi samo ono što se koristi.
#pragma once
#include <windows.h>
#include <wincrypt.h>
#include <winscard.h>

#define CARD_BUFFER_SIZE_ONLY 0x20000000
#define CARD_PADDING_INFO_PRESENT 0x40000000
#define CARD_PADDING_PKCS1 2
#define CARD_PADDING_PSS 4
#define CARD_UNKNOWN ((DWORD)-1)
#define ROLE_EVERYONE 0
#define ROLE_USER 1
#define CARD_VERSION 6 // najviša verzija koju drajver podržava

typedef struct { DWORD dwVersion; BOOL fCertificateCompression, fKeyGen; } CARD_CAPABILITIES;
typedef struct { DWORD dwVersion, dwReserved, cbSigPublicKey; BYTE *pbSigPublicKey; DWORD cbKeyExPublicKey; BYTE *pbKeyExPublicKey; } CONTAINER_INFO;
typedef struct { DWORD dwVersion, cbFileSize; int AccessCondition; } CARD_FILE_INFO;
typedef struct { DWORD dwVersion, dwBytesAvailable, dwKeyContainersAvailable, dwMaxKeyContainers; } CARD_FREE_SPACE_INFO;
typedef struct { DWORD dwVersion, dwMinimumBitlen, dwDefaultBitlen, dwMaximumBitlen, dwIncrementalBitlen; } CARD_KEY_SIZES;
typedef struct { BYTE bVersion, bPinsFreshness; WORD wContainersFreshness, wFilesFreshness; } CARD_CACHE_FILE;
typedef struct { WCHAR wszGuid[40]; BYTE bFlags, bReserved; WORD wSigKeySizeBits, wKeyExchangeKeySizeBits; } CONTAINER_MAP_RECORD;
typedef struct { DWORD dwVersion; int PinCachePolicyType; DWORD dwPinCachePolicyInfo; } PIN_CACHE_POLICY;
typedef struct { DWORD dwVersion; int PinType, PinPurpose; DWORD dwChangePermission, dwUnblockPermission; PIN_CACHE_POLICY PinCachePolicy; DWORD dwFlags; } PIN_INFO;

typedef struct {
	DWORD dwVersion;
	BYTE bContainerIndex;
	DWORD dwKeySpec, dwSigningFlags;
	ALG_ID aiHashAlg;
	BYTE *pbData;
	DWORD cbData;
	BYTE *pbSignedData;
	DWORD cbSignedData;
	void *pPaddingInfo; // od verzije 2
	DWORD dwPaddingType;
} CARD_SIGNING_INFO;

typedef struct CARD_DATA CARD_DATA;
typedef DWORD(WINAPI *CARD_FN)(void); // funkcije koje drajver ne pruža ili ne poziva

struct CARD_DATA {
	DWORD dwVersion;
	BYTE *pbAtr;
	DWORD cbAtr;
	WCHAR *pwszCardName;
	void *(WINAPI *pfnCspAlloc)(SIZE_T);
	void *(WINAPI *pfnCspReAlloc)(void *, SIZE_T);
	void(WINAPI *pfnCspFree)(void *);
	CARD_FN pfnCspCacheAddFile, pfnCspCacheLookupFile, pfnCspCacheDeleteFile;
	void *pvCacheContext;
	CARD_FN pfnCspPadData;
	SCARDCONTEXT hSCardCtx;
	SCARDHANDLE hScard;
	void *pvVendorSpecific;
	DWORD(WINAPI *pfnCardDeleteContext)(CARD_DATA *);
	DWORD(WINAPI *pfnCardQueryCapabilities)(CARD_DATA *, CARD_CAPABILITIES *);
	DWORD(WINAPI *pfnCardDeleteContainer)(CARD_DATA *, BYTE, DWORD);
	DWORD(WINAPI *pfnCardCreateContainer)(CARD_DATA *, BYTE, DWORD, DWORD, DWORD, BYTE *);
	DWORD(WINAPI *pfnCardGetContainerInfo)(CARD_DATA *, BYTE, DWORD, CONTAINER_INFO *);
	DWORD(WINAPI *pfnCardAuthenticatePin)(CARD_DATA *, WCHAR *, BYTE *, DWORD, DWORD *);
	DWORD(WINAPI *pfnCardGetChallenge)(CARD_DATA *, BYTE **, DWORD *);
	DWORD(WINAPI *pfnCardAuthenticateChallenge)(CARD_DATA *, BYTE *, DWORD, DWORD *);
	DWORD(WINAPI *pfnCardUnblockPin)(CARD_DATA *, WCHAR *, BYTE *, DWORD, BYTE *, DWORD, DWORD, DWORD);
	DWORD(WINAPI *pfnCardChangeAuthenticator)(CARD_DATA *, WCHAR *, BYTE *, DWORD, BYTE *, DWORD, DWORD, DWORD, DWORD *);
	DWORD(WINAPI *pfnCardDeauthenticate)(CARD_DATA *, WCHAR *, DWORD);
	DWORD(WINAPI *pfnCardCreateDirectory)(CARD_DATA *, char *, int);
	DWORD(WINAPI *pfnCardDeleteDirectory)(CARD_DATA *, char *);
	void *pvUnused3, *pvUnused4;
	DWORD(WINAPI *pfnCardCreateFile)(CARD_DATA *, char *, char *, DWORD, int);
	DWORD(WINAPI *pfnCardReadFile)(CARD_DATA *, char *, char *, DWORD, BYTE **, DWORD *);
	DWORD(WINAPI *pfnCardWriteFile)(CARD_DATA *, char *, char *, DWORD, BYTE *, DWORD);
	DWORD(WINAPI *pfnCardDeleteFile)(CARD_DATA *, char *, char *, DWORD);
	DWORD(WINAPI *pfnCardEnumFiles)(CARD_DATA *, char *, char **, DWORD *, DWORD);
	DWORD(WINAPI *pfnCardGetFileInfo)(CARD_DATA *, char *, char *, CARD_FILE_INFO *);
	DWORD(WINAPI *pfnCardQueryFreeSpace)(CARD_DATA *, DWORD, CARD_FREE_SPACE_INFO *);
	DWORD(WINAPI *pfnCardQueryKeySizes)(CARD_DATA *, DWORD, DWORD, CARD_KEY_SIZES *);
	DWORD(WINAPI *pfnCardSignData)(CARD_DATA *, CARD_SIGNING_INFO *);
	DWORD(WINAPI *pfnCardRSADecrypt)(CARD_DATA *, void *);
	DWORD(WINAPI *pfnCardConstructDHAgreement)(CARD_DATA *, void *);
	// verzija 5
	DWORD(WINAPI *pfnCardDeriveKey)(CARD_DATA *, void *);
	DWORD(WINAPI *pfnCardDestroyDHAgreement)(CARD_DATA *, BYTE, DWORD);
	CARD_FN pfnCspGetDHAgreement;
	// verzija 6
	DWORD(WINAPI *pfnCardGetChallengeEx)(CARD_DATA *, DWORD, BYTE **, DWORD *, DWORD);
	DWORD(WINAPI *pfnCardAuthenticateEx)(CARD_DATA *, DWORD, DWORD, BYTE *, DWORD, BYTE **, DWORD *, DWORD *);
	DWORD(WINAPI *pfnCardChangeAuthenticatorEx)(CARD_DATA *, DWORD, DWORD, BYTE *, DWORD, DWORD, BYTE *, DWORD, DWORD, DWORD *);
	DWORD(WINAPI *pfnCardDeauthenticateEx)(CARD_DATA *, DWORD, DWORD);
	DWORD(WINAPI *pfnCardGetContainerProperty)(CARD_DATA *, BYTE, const WCHAR *, BYTE *, DWORD, DWORD *, DWORD);
	DWORD(WINAPI *pfnCardSetContainerProperty)(CARD_DATA *, BYTE, const WCHAR *, BYTE *, DWORD, DWORD);
	DWORD(WINAPI *pfnCardGetProperty)(CARD_DATA *, const WCHAR *, BYTE *, DWORD, DWORD *, DWORD);
	DWORD(WINAPI *pfnCardSetProperty)(CARD_DATA *, const WCHAR *, BYTE *, DWORD, DWORD);
};
