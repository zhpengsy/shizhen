package testkit

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows 11 x64 PROCESS_MEMORY_COUNTERS_EX2, measured inside a test
// process. Test windows never take focus or receive the user's input.
func WorkingSet() string {
	var data struct {
		size, faults                                                          uint32
		peak, working, poolPeak, pool, nonPagedPeak, nonPaged, page, peakPage uintptr
		commit, privateWS, shared                                             uintptr
	}
	data.size = uint32(unsafe.Sizeof(data))
	ok, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo").Call(
		uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&data)), uintptr(data.size))
	if ok == 0 {
		return err.Error()
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	return fmt.Sprintf("private WS %.1f MiB  working set %.1f MiB  heap %.1f MiB  commit %.1f MiB",
		float64(data.privateWS)/1048576, float64(data.working)/1048576, float64(mem.HeapAlloc)/1048576, float64(data.commit)/1048576)
}
