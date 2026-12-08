package watch

import (
	"syscall"
	"unsafe"
)

func unsafePointer(b *byte) *syscall.InotifyEvent { return (*syscall.InotifyEvent)(unsafe.Pointer(b)) }
