//go:build !windows

package main

// Mac- og Linux-filene er ikke kodesignert. Oversikten sier det som det er.
func egenSignatur() string { return "" }
