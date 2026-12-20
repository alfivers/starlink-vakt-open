//go:build !windows

package main

// Lenkene åpnes av systemet selv på Mac og Linux, så diagnosen trenger ikke navnet der.
func standardNettleser() string { return "" }
