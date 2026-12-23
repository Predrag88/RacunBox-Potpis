// Proba: da li macOS prihvata dodatak za kartice bez Apple Developer naloga.
#import <CryptoTokenKit/CryptoTokenKit.h>
#import <os/log.h>
@interface ProbaDriver : TKSmartCardTokenDriver <TKSmartCardTokenDriverDelegate>
@end
@implementation ProbaDriver
- (instancetype)init { if ((self = [super init])) { self.delegate = self; os_log(OS_LOG_DEFAULT, "RBPROBA dodatak je ucitan"); } return self; }
- (TKSmartCardToken *)tokenDriver:(TKSmartCardTokenDriver *)d createTokenForSmartCard:(TKSmartCard *)c AID:(NSData *)aid error:(NSError **)e {
  os_log(OS_LOG_DEFAULT, "RBPROBA kartica je ubacena");
  return [[TKSmartCardToken alloc] initWithSmartCard:c AID:aid instanceID:@"proba" tokenDriver:d];
}
@end
