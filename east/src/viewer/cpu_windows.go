package main

import (
	"fmt"
	"math/bits"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")
var pdh = syscall.NewLazyDLL("pdh.dll")

func topology() []uintptr {
	type entry struct {
		mask     uintptr
		relation uint32
		pad      uint32
		extra    [16]byte
	}
	var buf [512]entry
	n := uint32(unsafe.Sizeof(buf))
	ok, _, _ := kernel.NewProc("GetLogicalProcessorInformation").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return nil
	}
	var cores []uintptr
	for _, v := range buf[:int(n)/int(unsafe.Sizeof(entry{}))] {
		if v.relation == 0 && v.mask != 0 {
			cores = append(cores, v.mask)
		}
	}
	return cores
}
func setMask(pid int, mask uintptr) error {
	h, e := syscall.OpenProcess(0x0600, false, uint32(pid))
	if e != nil {
		return e
	}
	defer syscall.CloseHandle(h)
	if ok, _, e := kernel.NewProc("SetProcessAffinityMask").Call(uintptr(h), mask); ok == 0 {
		return e
	}
	var proc, system uintptr
	ok, _, e := kernel.NewProc("GetProcessAffinityMask").Call(uintptr(h), uintptr(unsafe.Pointer(&proc)), uintptr(unsafe.Pointer(&system)))
	if ok == 0 {
		return e
	}
	if proc != mask {
		return fmt.Errorf("affinity mismatch")
	}
	say(fmt.Sprintf("Viewer affinity verified at start: 0x%X (%d logical CPUs)", proc, bits.OnesCount(uint(proc))))
	return nil
}
func monitor(cores []uintptr, profile string, pid int) func() {
	noop := func() {}
	if len(cores) == 0 {
		say("CPU topology unavailable")
		return noop
	}
	var q uintptr
	if rc, _, _ := pdh.NewProc("PdhOpenQueryW").Call(0, 0, uintptr(unsafe.Pointer(&q))); rc != 0 {
		say("No PDH query")
		return noop
	}
	closeQ := func() { pdh.NewProc("PdhCloseQuery").Call(q) }
	counters := []uintptr{}
	for _, m := range cores {
		for m != 0 {
			n := bits.TrailingZeros(uint(m))
			m &= m - 1
			path, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`\Processor(%d)\%% Processor Time`, n))
			var counter uintptr
			rc, _, _ := pdh.NewProc("PdhAddEnglishCounterW").Call(q, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&counter)))
			runtime.KeepAlive(path)
			if rc != 0 {
				say("Windows CPU counters unavailable", rc)
				closeQ()
				return noop
			}
			counters = append(counters, counter)
		}
	}
	dedicated := gpuCounter(q, "Dedicated Usage")
	shared := gpuCounter(q, "Shared Usage")
	collect := pdh.NewProc("PdhCollectQueryData")
	value := pdh.NewProc("PdhGetFormattedCounterValue")
	if rc, _, _ := collect.Call(q); rc != 0 {
		closeQ()
		say("Cannot sample CPU counters")
		return noop
	}
	name := "CPU-" + profile + "-" + time.Now().Format("20060102-150405.000") + ".csv"
	f, e := os.Create(name)
	if e != nil {
		say(e)
		closeQ()
		return noop
	}
	say("System CPU usage each second:", name)
	process, _ := syscall.OpenProcess(0x0410, false, uint32(pid))
	fmt.Fprintln(f, cpuHeader(cores)+",viewer_GPU_dedicated_MiB,viewer_GPU_shared_MiB,viewer_WS_MiB,viewer_private_commit_MiB,system_available_MiB,viewer_cpu_pct")
	sums := make([]float64, len(counters))
	counts := make([]int, len(counters))
	done, exit := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(exit)
		if process != 0 {
			defer syscall.CloseHandle(process)
		}
		defer closeQ()
		defer f.Close()
		start := time.Now()
		prevAt, prevCPU := start, cpuSeconds(process)
		var samples, accum float64
		defer func() {
			if samples > 0 {
				say(fmt.Sprintf("Viewer CPU mean %.2f%% of machine, %d samples", accum/samples, int(samples)))
			}
		}()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				if rc, _, _ := collect.Call(q); rc != 0 {
					continue
				}
				line := fmt.Sprintf("%.2f", time.Since(start).Seconds())
				for i, h := range counters {
					var v struct {
						status, pad uint32
						number      float64
					}
					rc, _, _ := value.Call(h, 0x200, 0, uintptr(unsafe.Pointer(&v)))
					if rc == 0 && v.status <= 1 {
						sums[i] += v.number
						counts[i]++
						line += fmt.Sprintf(",%.1f", v.number)
					} else {
						line += ","
					}
				}
				now, sec := time.Now(), cpuSeconds(process)
				pct := ""
				if sec >= prevCPU && prevCPU >= 0 && len(counters) > 0 {
					v := 100 * (sec - prevCPU) / now.Sub(prevAt).Seconds() / float64(len(counters))
					pct = fmt.Sprintf("%.3f", v)
					samples++
					accum += v
				}
				prevAt, prevCPU = now, sec
				fmt.Fprintln(f, line+","+gpuMB(dedicated, pid)+","+gpuMB(shared, pid)+","+ramMB(process)+","+pct)
			}
		}
	}()
	return func() {
		close(done)
		<-exit
		labels := strings.Split(cpuHeader(cores), ",")
		say("System CPU mean including loading, entire session:")
		for i, n := range counts {
			if n > 0 {
				say(fmt.Sprintf("%s  %.1f%%", labels[i+1], sums[i]/float64(n)))
			}
		}
	}
}
func runMeasured(path, profile, option string) error {
	cores := topology()
	mask, e := selectMask(cores, option)
	if e != nil {
		return e
	}
	c := exec.Command(path)
	c.Dir = viewer
	c.Stdout = output
	c.Stderr = output
	if e = c.Start(); e != nil {
		return e
	}
	if mask != 0 {
		if e = setMask(c.Process.Pid, mask); e != nil {
			say("WARNING: Affinity not verified. Do not use this run for comparison:", e)
		}
	}
	stop := monitor(cores, profile, c.Process.Pid)
	defer stop()
	return c.Wait()
}

func cpuSeconds(h syscall.Handle) float64 {
	if h == 0 {
		return -1
	}
	var creation, exit, k, u syscall.Filetime
	if syscall.GetProcessTimes(h, &creation, &exit, &k, &u) != nil {
		return -1
	}
	return float64((uint64(k.HighDateTime)<<32|uint64(k.LowDateTime))+(uint64(u.HighDateTime)<<32|uint64(u.LowDateTime))) / 1e7
}
