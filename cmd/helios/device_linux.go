package main

import (
	"bufio"
	"os"
	"slices"
	"strconv"
	"strings"
)

// platformDevice reads the distribution's name, the processor's model, and
// the memory in bytes from /etc/os-release, /proc/cpuinfo, and /proc/meminfo.
func platformDevice() (version, cpu string, memory uint64) {
	version = fileField("/etc/os-release", "=", "PRETTY_NAME")
	if version == "" {
		version = fileField("/usr/lib/os-release", "=", "PRETTY_NAME")
	}
	// x86 names its model "model name"; some ARM boards say only "Hardware" or nothing.
	cpu = fileField("/proc/cpuinfo", ":", "model name", "Hardware")
	kb, _ := strconv.ParseUint(strings.TrimSuffix(fileField("/proc/meminfo", ":", "MemTotal"), " kB"), 10, 64)
	return version, cpu, kb << 10
}

// fileField returns the value after the first line of path whose key is one
// of keys, followed by sep: "model name\t: Intel…" in /proc/cpuinfo, or
// PRETTY_NAME="Ubuntu 24.04" in os-release. It reads no further than that line.
func fileField(path, sep string, keys ...string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		k, v, ok := strings.Cut(s.Text(), sep)
		if ok && slices.Contains(keys, strings.TrimSpace(k)) {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}
