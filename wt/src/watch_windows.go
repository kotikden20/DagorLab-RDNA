package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"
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
func gpuValue(counter uintptr, pid int, engine bool) string {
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
		label := strings.ToLower(syscall.UTF16ToString(name))
		if strings.HasPrefix(label, prefix) {
			if engine {
				if strings.Contains(label, "engtype_3d") {
					found = true
					if item.Value > total {
						total = item.Value
					}
				}
				continue
			}
			found = true
			total += item.Value
		}
	}
	runtime.KeepAlive(buf)
	if !found {
		return ""
	}
	if engine {
		return fmt.Sprintf("%.1f", total)
	}
	return fmt.Sprintf("%.1f", total/1048576)
}

var pdh = syscall.NewLazyDLL("pdh.dll")

func processes() (int, bool, error) {
	h, e := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if e != nil {
		return 0, false, e
	}
	defer syscall.CloseHandle(h)
	var p syscall.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	pid := 0
	active := false
	for e = syscall.Process32First(h, &p); e == nil; e = syscall.Process32Next(h, &p) {
		switch strings.ToLower(syscall.UTF16ToString(p.ExeFile[:])) {
		case "aces.exe", "aces-min-cpu.exe":
			pid = int(p.ProcessID)
			active = true
		case "launcher.exe", "aces_be.exe", "beac_wt_mlauncher.exe":
			active = true
		}
	}
	if e != syscall.ERROR_NO_MORE_FILES {
		return 0, false, e
	}
	return pid, active, nil
}
func busy() bool { _, a, e := processes(); return a || e != nil }
func watch() {
	pid, _, e := processes()
	if e != nil || pid == 0 {
		fmt.Println("Start War Thunder through Steam, then choose 8.")
		return
	}
	var q uintptr
	if rc, _, _ := pdh.NewProc("PdhOpenQueryW").Call(0, 0, uintptr(unsafe.Pointer(&q))); rc != 0 {
		fmt.Println("PDH unavailable")
		return
	}
	defer pdh.NewProc("PdhCloseQuery").Call(q)
	add := func(s string) uintptr {
		var h uintptr
		u, _ := syscall.UTF16PtrFromString(s)
		pdh.NewProc("PdhAddEnglishCounterW").Call(q, uintptr(unsafe.Pointer(u)), 0, uintptr(unsafe.Pointer(&h)))
		runtime.KeepAlive(u)
		return h
	}
	cpu := add(`\Processor(_Total)\% Processor Time`)
	eng := add(`\GPU Engine(*)\Utilization Percentage`)
	ram := add(`\Memory\Available MBytes`)
	d, s := gpuCounter(q, "Dedicated Usage"), gpuCounter(q, "Shared Usage")
	collect := pdh.NewProc("PdhCollectQueryData")
	collect.Call(q)
	get := func(h uintptr) string {
		var v memoryItem
		if h == 0 {
			return ""
		}
		r, _, _ := pdh.NewProc("PdhGetFormattedCounterValue").Call(h, 0x200, 0, uintptr(unsafe.Pointer(&v.Status)))
		if r != 0 || v.Status > 1 {
			return ""
		}
		return fmt.Sprintf("%.1f", v.Value)
	}
	f, e := os.Create("WT-" + time.Now().Format("20060102-150405") + ".csv")
	if e != nil {
		fmt.Println(e)
		return
	}
	defer f.Close()
	fmt.Fprintln(f, "elapsed_s,system_cpu_pct,aces_max_3d_engine_pct,aces_dedicated_MiB,aces_shared_MiB,available_ram_MiB")
	fmt.Println("Recording 180 seconds or until game closes. Missing counters left blank.")
	start := time.Now()
	for i := 1; i <= 180; i++ {
		time.Sleep(time.Second)
		now, _, e := processes()
		if e != nil || now != pid {
			break
		}
		if rc, _, _ := collect.Call(q); rc != 0 {
			continue
		}
		if _, e := fmt.Fprintf(f, "%.2f,%s,%s,%s,%s,%s\n", time.Since(start).Seconds(), get(cpu), gpuValue(eng, pid, true), gpuValue(d, pid, false), gpuValue(s, pid, false), get(ram)); e != nil {
			fmt.Println(e)
			return
		}
	}
	fmt.Println("Log:", f.Name())
}
