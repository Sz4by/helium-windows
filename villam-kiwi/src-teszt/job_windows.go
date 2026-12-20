//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// Windows Job Object resource limits for the VANTA Teszt variant:
// total job memory cap (RAM) and hard CPU rate cap, applied to the
// browser process; renderer/GPU children spawned afterwards join
// the same job automatically. Limits update live when the panel
// saves a new config.

type jobBasicLimits struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type jobIoCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobExtendedLimits struct {
	BasicLimitInformation jobBasicLimits
	IoInfo                jobIoCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

type jobCpuRate struct {
	ControlFlags uint32
	CpuRate      uint32
}

const (
	jobObjectExtendedLimitInformation = 9
	jobObjectCpuRateControl           = 15
	jobLimitJobMemory                 = 0x00000200
	cpuRateEnable                     = 0x1
	cpuRateHardCap                    = 0x4
	processAllAccess                  = 0x001F0FFF
)

type gxJob struct {
	handle uintptr
}

func newGXJob() *gxJob {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	create := kernel32.NewProc("CreateJobObjectW")
	h, _, _ := create.Call(0, 0)
	if h == 0 {
		return nil
	}
	return &gxJob{handle: h}
}

func (j *gxJob) assign(pid int) {
	if j == nil {
		return
	}
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	open := kernel32.NewProc("OpenProcess")
	assign := kernel32.NewProc("AssignProcessToJobObject")
	closeHandle := kernel32.NewProc("CloseHandle")
	proc, _, _ := open.Call(processAllAccess, 0, uintptr(pid))
	if proc == 0 {
		return
	}
	defer closeHandle.Call(proc)
	assign.Call(j.handle, proc)
}

func (j *gxJob) apply(c GXConfig) {
	if j == nil {
		return
	}
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	setInfo := kernel32.NewProc("SetInformationJobObject")
	var ext jobExtendedLimits
	if c.Enabled && c.RamMB > 0 {
		ext.BasicLimitInformation.LimitFlags = jobLimitJobMemory
		ext.JobMemoryLimit = uintptr(c.RamMB) * 1024 * 1024
	}
	setInfo.Call(j.handle, jobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&ext)), uintptr(unsafe.Sizeof(ext)))
	var cpu jobCpuRate
	if c.Enabled && c.CpuPercent < 100 {
		cpu.ControlFlags = cpuRateEnable | cpuRateHardCap
		cpu.CpuRate = uint32(c.CpuPercent) * 100 // 10000 = 100%
	}
	setInfo.Call(j.handle, jobObjectCpuRateControl,
		uintptr(unsafe.Pointer(&cpu)), uintptr(unsafe.Sizeof(cpu)))
}
