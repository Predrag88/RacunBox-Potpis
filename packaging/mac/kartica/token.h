#pragma once
#import <CryptoTokenKit/CryptoTokenKit.h>
#include "kartica.h"

@interface RBToken : TKSmartCardToken <TKTokenDelegate>
@end

@interface RBTokenDriver : TKSmartCardTokenDriver <TKSmartCardTokenDriverDelegate>
@end

// PIN se kartici šalje samo odavde, jednom za svaki unos korisnika.
@interface RBAuth : TKTokenSmartCardPINAuthOperation
@end

@interface RBTokenSession : TKSmartCardTokenSession <TKTokenSessionDelegate>
- (NSData *)signBlock:(NSData *)block key:(TKTokenObjectID)key error:(NSError **)error;
@end
