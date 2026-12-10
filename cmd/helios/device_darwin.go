package main

import (
	"encoding/binary"
	"syscall"
)

// platformDevice asks sysctl for the macOS version, the processor's name,
// such as "Apple M2", and the memory in bytes.
func platformDevice() (version, cpu string, memory uint64) {
	version, _ = syscall.Sysctl("kern.osproductversion")
	cpu, _ = syscall.Sysctl("machdep.cpu.brand_string")
	// hw.memsize is a 64-bit number, which Sysctl returns as its bytes with a trailing zero byte dropped.
	if raw, err := syscall.Sysctl("hw.memsize"); err == nil && len(raw) <= 8 {
		var b [8]byte
		copy(b[:], raw)
		memory = binary.LittleEndian.Uint64(b[:])
	}
	return version, cpu, memory
}
