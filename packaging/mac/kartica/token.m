// Dodatak koji sertifikat sa lične karte predaje macOS-u, pa ga vide Safari,
// Chrome i drugi programi. Pokreće ga sistem kad se kartica ubaci u čitač.
#import "token.h"
#import <CommonCrypto/CommonDigest.h>
#import <Security/Security.h>

// Kartica koju je sistem dao dodatku. Komande idu redom, svaka čeka odgovor.
static uint16_t card_send(void *ctx, const uint8_t *cmd, size_t cmd_len, uint8_t *out, size_t *out_len) {
	TKSmartCard *card = (__bridge TKSmartCard *)ctx;
	__block NSData *answer = nil;
	dispatch_semaphore_t done = dispatch_semaphore_create(0);
	[card transmitRequest:[NSData dataWithBytes:cmd length:cmd_len] reply:^(NSData *response, NSError *error) {
		answer = response;
		dispatch_semaphore_signal(done);
	}];
	dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
	size_t room = *out_len;
	*out_len = 0;
	if (answer.length < 2 || answer.length - 2 > room) return 0;
	const uint8_t *b = answer.bytes;
	*out_len = answer.length - 2;
	memcpy(out, b, *out_len);
	return (uint16_t)(b[*out_len] << 8 | b[*out_len + 1]);
}

static BOOL fail(NSError **error, TKErrorCode code) {
	if (error) *error = [NSError errorWithDomain:TKErrorDomain code:code userInfo:nil];
	return NO;
}

// for_login: sertifikat „Auth“. „Sign“ je za dokumente i samo bi zbunjivao pri prijavi.
static BOOL for_login(SecCertificateRef cert) {
	NSDictionary *values = CFBridgingRelease(SecCertificateCopyValues(cert, (__bridge CFArrayRef)@[(__bridge id)kSecOIDKeyUsage], NULL));
	NSNumber *usage = values[(__bridge id)kSecOIDKeyUsage][(__bridge id)kSecPropertyKeyValue];
	return ![usage isKindOfClass:NSNumber.class] || (usage.unsignedIntValue & kSecKeyUsageDigitalSignature);
}

@implementation RBAuth
- (BOOL)finishWithError:(NSError **)error {
	TKSmartCard *card = self.smartCard;
	const char *pin = self.PIN.UTF8String;
	if (!rb_pin_ok(pin)) return fail(error, TKErrorCodeAuthenticationFailed); // ne troši pokušaj
	__block uint16_t sw = 0;
	BOOL ok = [card inSessionWithError:error executeBlock:^BOOL(NSError **e) {
		if (!rb_select(card_send, (__bridge void *)card)) return fail(e, TKErrorCodeCommunicationError);
		sw = rb_verify(card_send, (__bridge void *)card, pin);
		if (sw == 0x9000) return YES;
		return fail(e, sw ? TKErrorCodeAuthenticationFailed : TKErrorCodeCommunicationError);
	}];
	self.PIN = nil;
	card.sensitive = ok;
	card.context = ok ? @YES : nil; // sistem ga briše kad se kartica izvadi ili resetuje
	return ok;
}
@end

@implementation RBTokenSession
- (TKTokenAuthOperation *)tokenSession:(TKTokenSession *)session beginAuthForOperation:(TKTokenOperation)operation constraint:(TKTokenOperationConstraint)constraint error:(NSError **)error {
	RBAuth *auth = [RBAuth new];
	auth.smartCard = self.smartCard;
	auth.PINFormat.charset = TKSmartCardPINCharsetNumeric;
	auth.PINFormat.minPINLength = 4;
	auth.PINFormat.maxPINLength = 8;
	return auth; // bez APDUTemplate, pa sistem sam ne šalje ništa
}

- (BOOL)tokenSession:(TKTokenSession *)session supportsOperation:(TKTokenOperation)operation usingKey:(TKTokenObjectID)key algorithm:(TKTokenKeyAlgorithm *)algorithm {
	// Sistem sam dopunjava blok (PKCS#1 ili PSS), a kartica samo računa.
	return operation == TKTokenOperationSignData && [algorithm isAlgorithm:kSecKeyAlgorithmRSASignatureRaw];
}

- (NSData *)tokenSession:(TKTokenSession *)session signData:(NSData *)data usingKey:(TKTokenObjectID)key algorithm:(TKTokenKeyAlgorithm *)algorithm error:(NSError **)error {
	return [self signBlock:data key:key error:error];
}

- (NSData *)signBlock:(NSData *)block key:(TKTokenObjectID)key error:(NSError **)error {
	NSData *file = key;
	if (block.length != 256 || ![file isKindOfClass:NSData.class] || file.length != 2) return fail(error, TKErrorCodeBadParameter), nil;
	TKSmartCard *card = self.smartCard;
	if (!card.context) return fail(error, TKErrorCodeAuthenticationNeeded), nil;
	NSMutableData *signature = [NSMutableData dataWithLength:256];
	BOOL ok = [card inSessionWithError:error executeBlock:^BOOL(NSError **e) {
		uint16_t sw = rb_sign(card_send, (__bridge void *)card, file.bytes, block.bytes, signature.mutableBytes);
		if (sw == 0x9000) return YES;
		// Drugi program je u međuvremenu koristio karticu: traži se nov unos PIN-a.
		card.context = nil;
		return fail(e, sw ? TKErrorCodeAuthenticationNeeded : TKErrorCodeCommunicationError);
	}];
	return ok ? signature : nil;
}
@end

@implementation RBToken
- (TKTokenSession *)token:(TKToken *)token createSessionWithError:(NSError **)error {
	RBTokenSession *session = [[RBTokenSession alloc] initWithToken:self];
	session.delegate = session;
	return session;
}
@end

@implementation RBTokenDriver
- (instancetype)init {
	if ((self = [super init])) self.delegate = self;
	return self;
}

- (TKSmartCardToken *)tokenDriver:(TKSmartCardTokenDriver *)driver createTokenForSmartCard:(TKSmartCard *)card AID:(NSData *)AID error:(NSError **)error {
	NSMutableArray<TKTokenKeychainItem *> *items = [NSMutableArray array];
	CC_SHA256_CTX hash;
	CC_SHA256_Init(&hash);
	CC_SHA256_CTX *hashing = &hash;
	BOOL ok = [card inSessionWithError:error executeBlock:^BOOL(NSError **e) {
		rb_key keys[RB_MAX_KEYS];
		int count = rb_select(card_send, (__bridge void *)card) ? rb_load(card_send, (__bridge void *)card, keys) : -1;
		for (int i = 0; i < count; i++) {
			CC_SHA256_Update(hashing, keys[i].cert, (CC_LONG)keys[i].cert_len);
			id cert = CFBridgingRelease(SecCertificateCreateWithData(NULL, (__bridge CFDataRef)[NSData dataWithBytes:keys[i].cert length:keys[i].cert_len]));
			if (!cert || !for_login((__bridge SecCertificateRef)cert)) continue;
			NSData *file = [NSData dataWithBytes:keys[i].key length:2];
			NSString *name = CFBridgingRelease(SecCertificateCopySubjectSummary((__bridge SecCertificateRef)cert));
			TKTokenKeychainCertificate *c = [[TKTokenKeychainCertificate alloc] initWithCertificate:(__bridge SecCertificateRef)cert objectID:[@"cert-" stringByAppendingFormat:@"%02x%02x", keys[i].key[0], keys[i].key[1]]];
			TKTokenKeychainKey *k = [[TKTokenKeychainKey alloc] initWithCertificate:(__bridge SecCertificateRef)cert objectID:file];
			c.label = k.label = name;
			k.canSign = YES;
			k.canDecrypt = k.canPerformKeyExchange = k.suitableForLogin = NO;
			k.constraints = @{@(TKTokenOperationSignData): @"PIN"};
			[items addObject:c];
			[items addObject:k];
		}
		if (count > 0) rb_free(keys, count);
		return items.count ? YES : fail(e, TKErrorCodeTokenNotFound); // nije lična karta ili nema sertifikat
	}];
	if (!ok) return nil;
	// Oznaka kartice je otisak sertifikata, bez podataka o vlasniku.
	uint8_t digest[CC_SHA256_DIGEST_LENGTH];
	CC_SHA256_Final(digest, &hash);
	NSMutableString *instance = [NSMutableString string];
	for (int i = 0; i < 16; i++) [instance appendFormat:@"%02x", digest[i]];
	RBToken *token = [[RBToken alloc] initWithSmartCard:card AID:AID instanceID:instance tokenDriver:driver];
	token.delegate = token;
	[token.keychainContents fillWithItems:items];
	return token;
}
@end
