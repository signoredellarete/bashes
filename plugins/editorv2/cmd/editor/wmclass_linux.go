//go:build editorwindow && cgo

package main

/*
#cgo pkg-config: glib-2.0
#include <glib.h>
#include <stdlib.h>
*/
import "C"

import "unsafe"

func init() {
	// GTK derives WM_CLASS before Wails applies Linux.ProgramName.
	name := C.CString(editorAppID)
	C.g_set_prgname(name)
	C.free(unsafe.Pointer(name))
}
