package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

func check(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	c := csv.NewReader(f)
	h, e := c.Read()
	if e != nil {
		return e
	}
	if len(h) == 1 {
		f.Seek(0, 0)
		c = csv.NewReader(f)
		c.Comma = ';'
		h, e = c.Read()
		if e != nil {
			return e
		}
	}
	idx := map[string]int{}
	for i, v := range h {
		idx[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(v, "\ufeff")))] = i
	}
	k, ok := idx["msbetweenpresents"]
	if !ok {
		k, ok = idx["frametime"]
	}
	if !ok {
		return fmt.Errorf("Need PresentMon CSV with MsBetweenPresents or FrameTime (ms)")
	}
	var a []float64
	var total float64
	var good, fast, bad int
	streams := map[string]bool{}
	for {
		r, e := c.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		if i, yes := idx["application"]; yes && !strings.Contains(strings.ToLower(r[i]), "dng_scene_viewer") {
			continue
		}
		id := ""
		for _, field := range []string{"processid", "swapchainaddress"} {
			if j, yes := idx[field]; yes {
				id += "/" + r[j]
			}
		}
		streams[id] = true
		v, e := strconv.ParseFloat(strings.ReplaceAll(r[k], ",", "."), 64)
		if e != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			bad++
			continue
		}
		a = append(a, v)
		total += v
		if v <= 1000.0/55 {
			good++
		}
		if v <= 1000.0/60 {
			fast++
		}
	}
	if len(streams) > 1 {
		return fmt.Errorf("Multiple streams. Export one viewer PID and swapchain")
	}
	if len(a) == 0 {
		return fmt.Errorf("No viewer intervals")
	}
	sort.Float64s(a)
	n := float64(len(a))
	fmt.Printf("%s: %d intervals, %d skipped, %.1fs, %.2f average FPS, P99 %.3f ms, within 55 FPS budget %.2f%%, within 60 FPS budget %.2f%%\n", h[k], len(a), bad, total/1000, 1000*n/total, a[int(math.Ceil(.99*n))-1], 100*float64(good)/n, 100*float64(fast)/n)
	return nil
}
func main() {
	for _, p := range os.Args[1:] {
		fmt.Println(p)
		if e := check(p); e != nil {
			fmt.Println(e)
		}
	}
	fmt.Println("Drag PresentMon CSV onto Frames10.exe. Enter to close.")
	fmt.Scanln()
}
