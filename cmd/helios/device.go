package main

import (
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// What `helios sync` tells the site about this computer, for reviewers: its
// operating system and version, the processor's architecture, model, and
// logical core count, and its memory in whole gigabytes. Nothing that names
// the computer or its owner: no hostname, username, serial number, or
// network address. Each detail is one file, registry, or sysctl read, so it
// costs nothing on an old laptop, and one that can't be read is left out.
type device struct {
	OS, OSVersion, Arch, CPU string
	Cores, MemoryGB          int
}

// deviceHeader is the X-Helios-Device header sync sends.
const deviceHeader = "X-Helios-Device"

// deviceDetailsEnv set to 0 leaves out the hardware details: the processor's
// architecture, model, and cores, and the memory. The operating system and
// its version still go.
const deviceDetailsEnv = "HELIOS_DEVICE_DETAILS"

func thisDevice() device {
	version, cpu, memory := platformDevice()
	if s := strings.ToLower(strings.TrimSpace(os.Getenv(deviceDetailsEnv))); s == "0" || s == "false" {
		return device{OS: runtime.GOOS, OSVersion: version}
	}
	return device{OS: runtime.GOOS, OSVersion: version, Arch: runtime.GOARCH, CPU: cpu,
		Cores: runtime.NumCPU(), MemoryGB: int((memory + 1<<29) >> 30)}
}

// encode writes d as a query string, as the header carries it.
func (d device) encode() string {
	v := url.Values{}
	text := func(k, s string) {
		if s = strings.Join(strings.Fields(s), " "); s != "" {
			v.Set(k, s[:min(len(s), 80)])
		}
	}
	text("os", d.OS)
	text("os_version", d.OSVersion)
	text("arch", d.Arch)
	text("cpu", d.CPU)
	if d.Cores > 0 {
		v.Set("cores", strconv.Itoa(d.Cores))
	}
	if d.MemoryGB > 0 {
		v.Set("memory_gb", strconv.Itoa(d.MemoryGB))
	}
	return v.Encode()
}
