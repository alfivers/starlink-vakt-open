package main

import "time"

var tikkFn = sysKernel.NewProc("GetTickCount64")

// maskinOppe er hvor lenge maskinen har vært på. 0 = ukjent.
func maskinOppe() time.Duration {
	if tikkFn.Find() != nil {
		return 0
	}
	r, _, _ := tikkFn.Call()
	return time.Duration(r) * time.Millisecond
}
