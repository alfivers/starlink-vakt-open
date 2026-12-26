//go:build !windows

package main

// Bare Windows-utgaven finnes i Microsoft Store.
func iButikk() bool          { return false }
func butikkStart(*bool) bool { return false }
