//go:build !windows

package main

import "errors"

// Snarvei på skrivebordet finnes bare på Windows. På Mac ligger appen i Programmer og ved klokka, og Linux har programmenyen.
const kanSkrivebord = false

func harSnarvei() bool { return false }

func settSkrivebord(bool) error { return errors.New("finnes bare på Windows") }
