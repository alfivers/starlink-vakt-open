//go:build !windows

package main

// Bare Windows sier fra om at nettet har en datagrense.
func datagrense() bool { return false }
