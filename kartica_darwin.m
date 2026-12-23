//go:build darwin && cgo

#import <Foundation/Foundation.h>
#import <Security/Security.h>
#include "kartica_darwin.h"

// karticaVidljiva: 1 kad macOS preko našeg dodatka nudi sertifikat drugim programima.
int karticaVidljiva(void) {
	@autoreleasepool {
		CFTypeRef found = NULL;
		SecItemCopyMatching((__bridge CFDictionaryRef)@{
			(__bridge id)kSecClass: (__bridge id)kSecClassIdentity,
			(__bridge id)kSecAttrAccessGroup: (__bridge id)kSecAttrAccessGroupToken,
			(__bridge id)kSecMatchLimit: (__bridge id)kSecMatchLimitAll,
			(__bridge id)kSecReturnAttributes: @YES,
		}, &found);
		for (NSDictionary *item in (NSArray *)CFBridgingRelease(found))
			if ([item[(__bridge id)kSecAttrTokenID] hasPrefix:@"rs.racunbox.karta.token:"]) return 1;
		return 0;
	}
}

// karticaIzdavalac dodaje sertifikat MUP-a u Keychain korisnika, bez ikakvog
// poverenja. Bez njega browser ne zna ko je izdao sertifikat i ne nudi ga.
int karticaIzdavalac(const void *der, int len) {
	@autoreleasepool {
		id cert = CFBridgingRelease(SecCertificateCreateWithData(NULL, (__bridge CFDataRef)[NSData dataWithBytes:der length:len]));
		if (!cert) return errSecParam;
		OSStatus status = SecItemAdd((__bridge CFDictionaryRef)@{
			(__bridge id)kSecClass: (__bridge id)kSecClassCertificate,
			(__bridge id)kSecValueRef: cert,
		}, NULL);
		return status == errSecDuplicateItem ? errSecSuccess : status;
	}
}
