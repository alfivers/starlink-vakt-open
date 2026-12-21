//go:build !windows && !darwin

package main

func lagNokkel(_, _ string) (string, error) { return "", errNokkelUtenLager }
func lesNokkel(_, _ string) (string, error) { return "", errNokkelBorte }
func glemNokkel(string)                     {}
func fastPlass(string) bool                 { return false }
