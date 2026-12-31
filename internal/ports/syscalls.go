package ports

import (
	"encoding/binary"
	"syscall"
	"unsafe"
)

// syscalls returns how many system calls the process has made, or nil if
// macOS won't tell, as for other users' processes. The count wraps around.
//
// It is proc_pidinfo(pid, PROC_PIDTASKINFO) from libproc, without cgo.
func syscalls(pid int) *uint32 {
	const (
		sysProcInfo  = 336
		callPIDInfo  = 2
		pidTaskInfo  = 4
		size         = 96 // struct proc_taskinfo
		syscallsUnix = 76 // offset of pti_syscalls_unix
	)
	var info [size]byte
	n, _, errno := syscall.Syscall6(sysProcInfo, callPIDInfo, uintptr(pid), pidTaskInfo, 0, uintptr(unsafe.Pointer(&info)), size)
	if errno != 0 || n != size {
		return nil
	}
	count := binary.NativeEndian.Uint32(info[syscallsUnix:])
	return &count
}
