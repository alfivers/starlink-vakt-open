package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// erMinnekort: mappa ligger på et minnekort eller en loddet eMMC (enheten heter mmcblk).
func erMinnekort(dir string) bool {
	var st syscall.Stat_t
	if syscall.Stat(dir, &st) != nil {
		return false
	}
	d := uint64(st.Dev)
	major, minor := d>>8&0xfff|d>>32&^0xfff, d&0xff|d>>12&^0xff
	if major == 0 { // et lagdelt filsystem uten egen enhet: se på hva rota ligger på
		b, _ := os.ReadFile("/proc/cmdline")
		return strings.Contains(string(b), "mmcblk")
	}
	p, err := filepath.EvalSymlinks(fmt.Sprintf("/sys/dev/block/%d:%d", major, minor))
	return err == nil && strings.Contains(p, "/mmcblk")
}
