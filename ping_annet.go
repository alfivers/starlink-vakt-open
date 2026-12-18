//go:build !windows && !linux && !darwin

package main

import "net"

// Andre systemer (f.eks. macOS): måler tiden det tar å åpne en forbindelse.
func nyPinger() (pinger, string) { return tcpPinger{}, "tcp" }

// På andre systemer finner ikke programmet ruteren selv. Brukeren kan skrive inn adressen.
func standardGateway() net.IP { return nil }
