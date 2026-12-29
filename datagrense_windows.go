//go:build windows

package main

import (
	"runtime"
	"sync"
	"time"
	"unsafe"
)

// Windows vet om nettet er merket som «forbruksbasert tilkobling», for eksempel mobildeling eller et mobilt
// bredbånd med datagrense. Da tas ikke de planlagte hastighetstestene (0.9.13). Tester du starter selv, går som før.

var (
	clsidNettliste   = iGUID{0xDCB00C01, 0x570F, 0x4A9B, [8]byte{0x8D, 0x69, 0x19, 0x9F, 0xDB, 0xA5, 0x72, 0x3B}} // NetworkListManager
	iidNettkostnad   = iGUID{0xDCB00008, 0x570F, 0x4A9B, [8]byte{0x8D, 0x69, 0x19, 0x9F, 0xDB, 0xA5, 0x72, 0x3B}} // INetworkCostManager
	datagrenseMu     sync.Mutex
	datagrenseTid    time.Time
	datagrenseSvaret bool
)

// harDatagrense tolker NLM_CONNECTION_COST: fast mengde, betaling per mengde, over grensen eller roaming.
func harDatagrense(kost uint32) bool { return kost&(0x2|0x4|0x10000|0x40000) != 0 }

func datagrense() bool {
	datagrenseMu.Lock()
	defer datagrenseMu.Unlock()
	if time.Since(datagrenseTid) < time.Minute {
		return datagrenseSvaret
	}
	datagrenseTid = time.Now()
	kost, ok := lesNettkostnad()
	datagrenseSvaret = ok && harDatagrense(kost)
	return datagrenseSvaret
}

func lesNettkostnad() (kost uint32, ok bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if iOle32.Load() != nil {
		return 0, false
	}
	if r, _, _ := iCoInitializeEx.Call(0, 0); int32(r) < 0 {
		return 0, false
	}
	defer iCoUninit.Call()
	var k unsafe.Pointer
	if r, _, _ := iCoCreate.Call(uintptr(unsafe.Pointer(&clsidNettliste)), 0, 0x17, uintptr(unsafe.Pointer(&iidNettkostnad)), uintptr(unsafe.Pointer(&k))); int32(r) < 0 || k == nil {
		return 0, false
	}
	defer comKall(k, 2)
	r := comKall(k, 3, uintptr(unsafe.Pointer(&kost)), 0) // GetCost for hele maskinen
	return kost, int32(r) >= 0
}
