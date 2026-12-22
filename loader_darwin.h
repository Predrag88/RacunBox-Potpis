#import <Cocoa/Cocoa.h>

// Animacija preko sajta dok se učitava; vidi loader_parts.h.
@interface LoaderView : NSView
- (void)showDark:(BOOL)dark;
- (void)hide;
@end
