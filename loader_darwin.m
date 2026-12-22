//go:build darwin && cgo

#import "loader_darwin.h"
#import <QuartzCore/QuartzCore.h>
#include "loader_parts.h"
#include <stdlib.h>

#define COUNT (sizeof parts / sizeof parts[0])
#define LOGO 130.0

// Oblici koriste samo apsolutne komande M, C, L i Z.
static CGPathRef newPath(const char *s) {
	CGMutablePathRef path = CGPathCreateMutable();
	char command = 0;
	while (*s) {
		if (*s == ' ' || *s == ',') { s++; continue; }
		if (*s == 'Z') { CGPathCloseSubpath(path); s++; continue; }
		if (*s == 'M' || *s == 'C' || *s == 'L') { command = *s++; continue; }
		double n[6];
		for (int i = 0, count = command == 'C' ? 6 : 2; i < count; i++) {
			char *end;
			n[i] = strtod(s, &end);
			if (end == s) return path; // neispravan oblik
			s = end;
		}
		if (command == 'M') CGPathMoveToPoint(path, NULL, n[0], n[1]);
		else if (command == 'L') CGPathAddLineToPoint(path, NULL, n[0], n[1]);
		else CGPathAddCurveToPoint(path, NULL, n[0], n[1], n[2], n[3], n[4], n[5]);
	}
	return path;
}

static double ease(double t) {
	t = t < 0 ? 0 : t > 1 ? 1 : t;
	return t * t * (3 - 2 * t);
}

@implementation LoaderView {
	CGPathRef paths[COUNT];
	NSTimer *timer;
	NSTimeInterval start;
	BOOL dark;
	NSUInteger shown; // poništava gašenje koje je u toku kad se ponovo prikaže
}

- (instancetype)init {
	self = [super initWithFrame:NSZeroRect];
	for (size_t i = 0; i < COUNT; i++) paths[i] = newPath(parts[i].path);
	self.wantsLayer = YES;
	self.hidden = YES;
	return self;
}

- (void)dealloc {
	for (size_t i = 0; i < COUNT; i++) CGPathRelease(paths[i]);
}

- (BOOL)isFlipped { return YES; }
// Klik ne sme da prođe do sajta koji se ne vidi.
- (void)mouseDown:(NSEvent *)event {}

- (void)showDark:(BOOL)value {
	dark = value;
	shown++;
	start = NSProcessInfo.processInfo.systemUptime;
	self.alphaValue = 1;
	self.hidden = NO;
	[timer invalidate];
	timer = nil;
	if (!NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion) {
		__weak LoaderView *view = self;
		timer = [NSTimer timerWithTimeInterval:1 / 60. repeats:YES block:^(NSTimer *t) { view.needsDisplay = YES; }];
		[NSRunLoop.mainRunLoop addTimer:timer forMode:NSRunLoopCommonModes];
	}
	self.needsDisplay = YES;
}

- (void)hide {
	if (self.hidden) return;
	NSUInteger current = shown;
	[NSAnimationContext runAnimationGroup:^(NSAnimationContext *context) {
		context.duration = .2;
		self.animator.alphaValue = 0;
	} completionHandler:^{
		if (current != self->shown) return;
		self.hidden = YES;
		[self->timer invalidate];
		self->timer = nil;
	}];
}

- (void)drawRect:(NSRect)dirty {
	double text = dark ? .91 : .145, back = dark ? 0x14 / 255. : 0xf5 / 255.;
	[[NSColor colorWithSRGBRed:back green:back blue:back alpha:1] setFill];
	NSRectFill(self.bounds);
	double t = timer ? NSProcessInfo.processInfo.systemUptime - start : 1e3; // bez animacije je znak odmah ceo
	double scale = LOGO / (SIZE + 80), size = SIZE * scale;
	NSPoint origin = NSMakePoint((self.bounds.size.width - size) / 2, (self.bounds.size.height - size) / 2 - 14);

	CGContextRef cr = NSGraphicsContext.currentContext.CGContext;
	CGContextSaveGState(cr);
	CGContextTranslateCTM(cr, origin.x, origin.y);
	CGContextScaleCTM(cr, scale, scale);
	for (size_t i = 0; i < COUNT; i++) {
		double p = ease((t - parts[i].delay) / ARRIVE), alpha = p;
		if (parts[i].line && timer && t > INTRO) {
			// Linija izbledi, pa se ponovo iscrta s leva na desno.
			double c = t - INTRO;
			c -= (int)(c / CYCLE) * CYCLE + parts[i].delay - .72;
			p = c < .3 ? 1 : ease((c - .3) / ARRIVE);
			alpha = c < .3 ? 1 - ease(c / .3) : p;
		}
		CGContextSaveGState(cr);
		if (parts[i].line) {
			CGFloat x = CGPathGetBoundingBox(paths[i]).origin.x;
			CGContextTranslateCTM(cr, x, 0);
			CGContextScaleCTM(cr, p > .001 ? p : .001, 1);
			CGContextTranslateCTM(cr, -x, 0);
		} else {
			CGContextTranslateCTM(cr, parts[i].x * (1 - p), parts[i].y * (1 - p));
		}
		if (parts[i].accent) CGContextSetRGBFillColor(cr, .439, .694, .878, alpha); // #70b1e0
		else CGContextSetRGBFillColor(cr, text, text, text, alpha);
		CGContextAddPath(cr, paths[i]);
		CGContextFillPath(cr);
		CGContextRestoreGState(cr);
	}
	CGContextRestoreGState(cr);

	NSDictionary *style = @{NSFontAttributeName: [NSFont systemFontOfSize:13], NSForegroundColorAttributeName: [NSColor colorWithSRGBRed:text green:text blue:text alpha:1]};
	NSString *label = @"Učitavanje…";
	[label drawAtPoint:NSMakePoint((self.bounds.size.width - [label sizeWithAttributes:style].width) / 2, origin.y + size + 22) withAttributes:style];
}
@end
