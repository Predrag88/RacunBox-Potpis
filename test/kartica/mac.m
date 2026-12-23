// Proverava dodatak kroz CryptoTokenKit, sa simuliranom karticom umesto čitača.
#import "../../packaging/mac/kartica/token.h"
#import <objc/runtime.h>
#include "lazna.h"

@interface LaznaKartica : TKSmartCard
@end
@implementation LaznaKartica {
	id stanje;
}
- (void)transmitRequest:(NSData *)request reply:(void (^)(NSData *, NSError *))reply {
	uint8_t out[300];
	size_t n = sizeof out - 2;
	uint16_t sw = lazna_send(0, request.bytes, request.length, out, &n);
	out[n] = sw >> 8, out[n + 1] = (uint8_t)sw;
	NSData *answer = [NSData dataWithBytes:out length:n + 2];
	dispatch_async(dispatch_get_global_queue(0, 0), ^{ reply(answer, nil); });
}
- (BOOL)inSessionWithError:(NSError **)error executeBlock:(BOOL (^)(NSError **))block { return block(error); }
- (id)context { return stanje; }
- (void)setContext:(id)c { stanje = c; }
- (BOOL)sensitive { return NO; }
- (void)setSensitive:(BOOL)s {}
@end

#define TREBA(x) do { if (!(x)) { NSLog(@"NIJE TACNO, red %d: %s", __LINE__, #x); return 1; } } while (0)

int main(int argc, char **argv) {
	@autoreleasepool {
		TREBA(argc == 5);
		lazna_napravi(argv[1], argv[2]);
		TKSmartCard *card = class_createInstance(LaznaKartica.class, 0);
		NSError *error = nil;
		RBTokenDriver *driver = [RBTokenDriver new];
		RBToken *token = (RBToken *)[driver tokenDriver:driver createTokenForSmartCard:card AID:nil error:&error];
		NSLog(@"token: %@ %@", token, error);
		TREBA(token);
		NSArray<TKTokenKeychainItem *> *items = token.keychainContents.items;
		NSLog(@"stavke: %@", items);
		TREBA(items.count == 2);
		RBTokenSession *session = (RBTokenSession *)[token token:token createSessionWithError:&error];
		TREBA(session);
		NSLog(@"kartica: %p, u sesiji: %p pa %p (%@), u tokenu: %p", card, session.smartCard, session.smartCard, [session.smartCard class], [(id)token respondsToSelector:@selector(smartCard)] ? [(id)token performSelector:@selector(smartCard)] : nil);
		if (!session.smartCard) { // bez pravog čitača sistem ne vezuje karticu za sesiju
			class_addMethod(RBTokenSession.class, @selector(smartCard), imp_implementationWithBlock(^(id me) { return card; }), "@@:");
		}
		NSData *block = [NSData dataWithContentsOfFile:@(argv[3])], *key = [NSData dataWithBytes:"\x60\x05" length:2];
		TREBA(![session signBlock:block key:key error:&error] && error.code == TKErrorCodeAuthenticationNeeded);
		RBAuth *auth = (RBAuth *)[session tokenSession:session beginAuthForOperation:TKTokenOperationSignData constraint:@"PIN" error:&error];
		TREBA(auth && !auth.APDUTemplate);
		auth.smartCard = card;
		auth.PIN = @"12";
		TREBA(![auth finishWithError:&error] && lazna_provere == 0);
		auth.PIN = @"9999";
		TREBA(![auth finishWithError:&error] && error.code == TKErrorCodeAuthenticationFailed && lazna_provere == 1);
		TREBA(![session signBlock:block key:key error:&error] && error.code == TKErrorCodeAuthenticationNeeded && lazna_provere == 1);
		auth.PIN = @"1234";
		TREBA([auth finishWithError:&error] && lazna_provere == 2 && !auth.PIN);
		NSData *signature = [session signBlock:block key:key error:&error];
		NSLog(@"potpis: %lu, greska: %@, stanje: %@ / %@", signature.length, error, card.context, session.smartCard.context);
		TREBA(signature.length == 256);
		TREBA([signature writeToFile:@(argv[4]) atomically:YES]);
		NSLog(@"dodatak: sve provere prolaze");
	}
	return 0;
}
