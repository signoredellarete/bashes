//go:build editorwindow && cgo

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

static void applyEditorIcon(void *context) {
	NSData *data = (NSData *)context;
	NSImage *image = [[NSImage alloc] initWithData:data];
	if (image) [NSApp setApplicationIconImage:image];
	[image release];
	[data release];
}

static void setEditorIcon(const void *bytes, size_t length) {
	// Copy the Go bytes before scheduling the AppKit call.
	NSData *data = [[NSData alloc] initWithBytes:bytes length:length];
	dispatch_async_f(dispatch_get_main_queue(), data, applyEditorIcon);
}
*/
import "C"

import "unsafe"

func init() {
	setDockIcon = func() {
		C.setEditorIcon(unsafe.Pointer(&editorIcon[0]), C.size_t(len(editorIcon)))
	}
}
