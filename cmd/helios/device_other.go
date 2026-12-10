//go:build !linux && !darwin && !windows

package main

// platformDevice knows nothing more on other systems; the site still gets the OS, architecture, and cores.
func platformDevice() (version, cpu string, memory uint64) { return "", "", 0 }
