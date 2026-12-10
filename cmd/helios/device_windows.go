package main

import (
	"fmt"
	"strconv"
	"syscall"
	"unsafe"
)

var globalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")

// platformDevice reads the Windows version and the processor's name from the
// registry, and the memory in bytes from GlobalMemoryStatusEx: no WMI, no
// PowerShell, nothing slow on an old laptop.
func platformDevice() (version, cpu string, memory uint64) {
	nt := `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	// ProductName says Windows 10 on Windows 11 too, so the build decides.
	if build, err := strconv.Atoi(registryText(nt, "CurrentBuild")); err == nil {
		name := "10"
		if build >= 22000 {
			name = "11"
		}
		release := registryText(nt, "DisplayVersion") // 21H2 and later
		if release == "" {
			release = registryText(nt, "ReleaseId")
		}
		if release != "" {
			name += " " + release
		}
		version = fmt.Sprintf("%s (build %d)", name, build)
	}
	cpu = registryText(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")
	var status struct {
		Length, MemoryLoad                     uint32
		TotalPhys, AvailPhys, TotalPageFile    uint64
		AvailPageFile, TotalVirtual, AvailVirt uint64
		AvailExtendedVirtual                   uint64
	}
	status.Length = uint32(unsafe.Sizeof(status))
	if ok, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status))); ok != 0 {
		memory = status.TotalPhys
	}
	return version, cpu, memory
}

// registryText reads a string value under HKEY_LOCAL_MACHINE, or "".
func registryText(path, name string) string {
	const wow64Key64 = 0x0100 // the 64-bit view, also from a 32-bit build
	var key syscall.Handle
	p, _ := syscall.UTF16PtrFromString(path)
	if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, p, 0, syscall.KEY_QUERY_VALUE|wow64Key64, &key) != nil {
		return ""
	}
	defer syscall.RegCloseKey(key)
	n, _ := syscall.UTF16PtrFromString(name)
	var buf [256]uint16
	size, kind := uint32(len(buf)*2), uint32(0)
	if syscall.RegQueryValueEx(key, n, nil, &kind, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil || kind != syscall.REG_SZ {
		return ""
	}
	return syscall.UTF16ToString(buf[:size/2])
}
