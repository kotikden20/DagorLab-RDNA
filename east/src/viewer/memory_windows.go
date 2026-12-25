package main

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// PDH_FMT_COUNTERVALUE_ITEM_W on Win64.
type memoryItem struct {
	Name        *uint16
	Status, Pad uint32
	Value       float64
}

func gpuCounter(q uintptr, kind string) uintptr {
	path, _ := syscall.UTF16PtrFromString(`\GPU Process Memory(*)\` + kind)
	var h uintptr
	rc, _, _ := pdh.NewProc("PdhAddEnglishCounterW").Call(q, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&h)))
	runtime.KeepAlive(path)
	if rc != 0 {
		return 0
	}
	return h
}
func gpuMB(counter uintptr, pid int) string {
	if counter == 0 {
		return ""
	}
	read := pdh.NewProc("PdhGetFormattedCounterArrayW")
	var n, count uint32
	read.Call(counter, 0x200, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&count)), 0)
	if n == 0 || n > 16<<20 {
		return ""
	}
	buf := make([]uint64, (n+7)/8)
	rc, _, _ := read.Call(counter, 0x200, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0])))
	if rc != 0 || uintptr(count)*unsafe.Sizeof(memoryItem{}) > uintptr(len(buf)*8) {
		return ""
	}
	prefix := fmt.Sprintf("pid_%d_", pid)
	found := false
	total := 0.0
	for _, item := range unsafe.Slice((*memoryItem)(unsafe.Pointer(&buf[0])), int(count)) {
		if item.Status > 1 || item.Name == nil {
			continue
		}
		var name []uint16
		for i := 0; i < 128; i++ {
			v := *(*uint16)(unsafe.Add(unsafe.Pointer(item.Name), 2*i))
			if v == 0 {
				break
			}
			name = append(name, v)
		}
		if strings.HasPrefix(strings.ToLower(syscall.UTF16ToString(name)), prefix) {
			found = true
			total += item.Value
		}
	}
	runtime.KeepAlive(buf)
	if !found {
		return ""
	}
	return fmt.Sprintf("%.1f", total/1048576)
}
func ramMB(h syscall.Handle) string {
	var m struct {
		Size, Load                                             uint32
		Total, Avail, Page, FreePage, Virtual, FreeVirtual, Ex uint64
	}
	m.Size = uint32(unsafe.Sizeof(m))
	var proc struct {
		Size, Faults                                                    uint32
		Peak, WS, PoolPeak, Pool, NonPeak, Non, Page, PeakPage, Private uintptr
	}
	proc.Size = uint32(unsafe.Sizeof(proc))
	var avail, ws, private string
	if ok, _, _ := kernel.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m))); ok != 0 {
		avail = fmt.Sprintf("%.1f", float64(m.Avail)/1048576)
	}
	if h != 0 {
		if ok, _, _ := kernel.NewProc("K32GetProcessMemoryInfo").Call(uintptr(h), uintptr(unsafe.Pointer(&proc)), uintptr(proc.Size)); ok != 0 {
			ws = fmt.Sprintf("%.1f", float64(proc.WS)/1048576)
			private = fmt.Sprintf("%.1f", float64(proc.Private)/1048576)
		}
	}
	return ws + "," + private + "," + avail
}
