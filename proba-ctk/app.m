#import <CryptoTokenKit/CryptoTokenKit.h>
int main(void) { @autoreleasepool {
  NSLog(@"dodaci koje macOS vidi: %@", TKTokenDriverConfiguration.driverConfigurations);
  NSLog(@"tokeni: %@", [TKTokenWatcher new].tokenIDs);
  [NSRunLoop.currentRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:5]]; } }
