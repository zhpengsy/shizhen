package testkit

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

type Usage struct {
	Private, Total, Heap, Commit uint64
	Handles, GDI, USER           uint32
}

var (
	kernel       = windows.NewLazySystemDLL("kernel32.dll")
	processInfo  = kernel.NewProc("K32GetProcessMemoryInfo")
	processCount = kernel.NewProc("GetProcessHandleCount")
	guiCount     = windows.NewLazySystemDLL("user32.dll").NewProc("GetGuiResources")
)

// Windows 11 x64 PROCESS_MEMORY_COUNTERS_EX2 and handle counts are
// measured inside the test process, never in the running tray instance.
func Resources() (Usage, error) {
	var data struct {
		size, faults                                                          uint32
		peak, working, poolPeak, pool, nonPagedPeak, nonPaged, page, peakPage uintptr
		commit, privateWS, shared                                             uintptr
	}
	data.size = uint32(unsafe.Sizeof(data))
	ok, _, err := processInfo.Call(
		uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&data)), uintptr(data.size))
	if ok == 0 {
		return Usage{}, err
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	v := Usage{Private: uint64(data.privateWS), Total: uint64(data.working), Heap: mem.HeapAlloc, Commit: uint64(data.commit)}
	p := uintptr(windows.CurrentProcess())
	if ok, _, err = processCount.Call(p, uintptr(unsafe.Pointer(&v.Handles))); ok == 0 {
		return Usage{}, err
	}
	gdi, _, _ := guiCount.Call(p, 0)
	user, _, _ := guiCount.Call(p, 1)
	v.GDI, v.USER = uint32(gdi), uint32(user)
	return v, nil
}

func (u Usage) String() string {
	return fmt.Sprintf("private WS %.1f MiB  working set %.1f MiB  heap %.1f MiB  commit %.1f MiB  handles %d  GDI %d  USER %d",
		float64(u.Private)/1048576, float64(u.Total)/1048576, float64(u.Heap)/1048576, float64(u.Commit)/1048576, u.Handles, u.GDI, u.USER)
}

func WorkingSet() string {
	u, err := Resources()
	if err != nil {
		return err.Error()
	}
	return u.String()
}
