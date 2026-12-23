//go:build perf && windows

package main

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"unsafe"
)

// On Windows, a handle opened while the process runs keeps its counters
// after it exits: the peak working set, and the bytes it read and wrote,
// which include files and pipes.
const (
	probeHasRSS   = true
	probeIOSource = "GetProcessIoCounters"
)

var (
	getProcessMemoryInfo = kernel32.NewProc("K32GetProcessMemoryInfo")
	getProcessIoCounters = kernel32.NewProc("GetProcessIoCounters")
)

// prepareProbe has nothing to build: the counters are the process's own.
func prepareProbe(*testing.T, string) int64 { return 0 }

type perfProbe struct{ h syscall.Handle }

func newProbe(*testing.T, *exec.Cmd) *perfProbe { return &perfProbe{} }

func (p *perfProbe) started(proc *os.Process) {
	const processQueryLimitedInformation = 0x1000
	p.h, _ = syscall.OpenProcess(processQueryLimitedInformation, false, uint32(proc.Pid))
}

func (p *perfProbe) finish(s *perfSample) {
	if p.h == 0 {
		return
	}
	defer syscall.CloseHandle(p.h)
	var mem struct {
		Cb, PageFaultCount                                 uint32
		PeakWorkingSetSize, WorkingSetSize                 uintptr
		QuotaPeakPagedPoolUsage, QuotaPagedPoolUsage       uintptr
		QuotaPeakNonPagedPoolUsage, QuotaNonPagedPoolUsage uintptr
		PagefileUsage, PeakPagefileUsage                   uintptr
	}
	mem.Cb = uint32(unsafe.Sizeof(mem))
	if ok, _, _ := getProcessMemoryInfo.Call(uintptr(p.h), uintptr(unsafe.Pointer(&mem)), uintptr(mem.Cb)); ok != 0 {
		s.rss = int64(mem.PeakWorkingSetSize)
	}
	var io struct {
		ReadOps, WriteOps, OtherOps       uint64
		ReadBytes, WriteBytes, OtherBytes uint64
	}
	if ok, _, _ := getProcessIoCounters.Call(uintptr(p.h), uintptr(unsafe.Pointer(&io))); ok != 0 {
		s.read, s.write = int64(io.ReadBytes), int64(io.WriteBytes)
	}
}
