//go:build windows

package main

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

// Alt programmet låner av Windows, hentes fra systemmappen med full sti. Uten det kunne en falsk fil ved siden av
// programmet (for eksempel i Nedlastinger) blitt lastet i stedet for den ekte. Stien spør vi Windows om, og ikke
// miljøvariablene, som andre programmer kan endre.
var (
	sysKernel  = syscall.NewLazyDLL("kernel32.dll") // alltid lastet fra før
	sysLastEx  = sysKernel.NewProc("LoadLibraryExW")
	sysMappeFn = sysKernel.NewProc("GetSystemDirectoryW")
	sysMappen  = finnSysMappe()
)

const lastBareSystem32 = 0x800 // LOAD_LIBRARY_SEARCH_SYSTEM32: gjelder også bibliotekene som følger med

func finnSysMappe() string {
	var b [syscall.MAX_PATH]uint16
	n, _, _ := sysMappeFn.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if n == 0 || int(n) >= len(b) {
		return `C:\Windows\System32`
	}
	return syscall.UTF16ToString(b[:n])
}

// sysFil gir full sti til en fil i systemmappen.
func sysFil(navn string) string { return filepath.Join(sysMappen, navn) }

// sysDLL laster et systembibliotek, bare fra systemmappen. Finnes det ikke, feiler kallene som før.
func sysDLL(navn string) *syscall.LazyDLL {
	if p, err := syscall.UTF16PtrFromString(navn); err == nil {
		sysLastEx.Call(uintptr(unsafe.Pointer(p)), 0, lastBareSystem32)
	}
	return syscall.NewLazyDLL(sysFil(navn))
}
