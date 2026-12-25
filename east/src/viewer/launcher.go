package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const viewer = "EastDistrict083/samples/dngSceneViewer/viewer"
const exe = viewer + "/windows-x86_64/dng_scene_viewer-dev.exe"

var output io.Writer = os.Stdout
var input = bufio.NewScanner(os.Stdin)

func say(a ...any) { fmt.Fprintln(output, a...) }
func bytes(p string) int64 {
	s, e := os.Stat(p)
	if e != nil {
		return -1
	}
	return s.Size()
}
func launch(dir, bin string, args ...string) error {
	c := exec.Command(bin, args...)
	c.Dir = dir
	c.Stdout = output
	c.Stderr = output
	return c.Run()
}
func logs() map[string]int64 {
	files := map[string]int64{}
	filepath.WalkDir(viewer, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".log", ".clog", ".txt":
			files[p] = bytes(p)
		}
		return nil
	})
	return files
}
func detect(before map[string]int64) (string, string, string) {
	re := regexp.MustCompile("threadpool inited for ([0-9]+) workers")
	drv := regexp.MustCompile("Set active_driver to ([0-9A-Fa-f]{8})")
	aa := regexp.MustCompile("(?i)(?:TSR|FSR) quality=[0-9]+, w=[0-9]+, h=[0-9]+|using AA method [a-z0-9_]+")
	w, api, mode := "?", "?", "?"
	var newest time.Time
	for p, n := range logs() {
		if n <= 0 {
			continue
		}
		s, e := os.Stat(p)
		if e != nil || s.ModTime().Before(newest) {
			continue
		}
		f, e := os.Open(p)
		if e != nil {
			continue
		}
		offset := before[p]
		if offset == n {
			f.Close()
			continue
		}
		if offset > 0 && offset < n {
			f.Seek(offset, io.SeekStart)
		}
		b, _ := io.ReadAll(io.LimitReader(f, 16<<20))
		f.Close()
		for _, fx := range []string{"dafx: GPU simulation mode", "dafx: CPU simulation mode"} {
			if strings.Contains(string(b), fx) {
				say("Engine log:", fx)
			}
		}
		a := drv.FindAllSubmatch(b, -1)
		t := re.FindAllSubmatch(b, -1)
		m := aa.FindAll(b, -1)
		if len(a)+len(t)+len(m) == 0 {
			continue
		}
		newest = s.ModTime()
		w, api, mode = "?", "?", "?"
		if len(t) > 0 {
			w = string(t[len(t)-1][1])
		}
		if len(a) > 0 {
			switch strings.ToUpper(string(a[len(a)-1][1])) {
			case "31315844":
				api = "DX11"
			case "4B4C5556":
				api = "VULKAN"
			case "32315844":
				api = "DX12"
			default:
				api = "other"
			}
		}
		if len(m) > 0 {
			mode = string(m[len(m)-1])
		}
	}
	return w, api, mode
}
func nativeConfig(driver, aa string) string {
	return fmt.Sprintf(`video{
 driver:t="%s"
 antialiasing_mode:t="%s"
 antialiasing_upscaling:t="native"
 antialiasing_fgc:i=0
 staticResolutionScale:r=100.0
 temporalUpsamplingRatio:r=100.0
 dynamicResolution{
  enabled:b=no
 }
}
`, driver, aa)
}
func run(request string) (err error) {
	x, err := parseExperiment(request)
	if err != nil {
		return err
	}
	profile := x.base
	quality := map[string]string{"native": "native", "t110": "110", "t120": "120", "uq": "ultra_quality"}[profile]
	driver := map[string]string{"dx11": "dx11", "dx12": "dx12", "fsraa": "dx12", "tsr12": "dx12"}[profile]
	binary := exe
	opt := profile == "amd" || profile == "vkamd"
	parallel := profile == "vk" || profile == "pfsr" || profile == "parallel" || opt
	if opt || parallel {
		driver = "dx12"
	}
	if profile == "vk" || profile == "vkamd" {
		driver = "vulkan"
		if bytes(viewer+"/compiledShaders/gameSpirV.ps50.shdump.bin") <= 0 {
			return fmt.Errorf("Missing Vulkan shaders. Run InstallAlly.exe first")
		}
	}
	if x.avx {
		binary = viewer + "/avx2/dng_scene_viewer-dev.exe"
		if bytes(binary) <= 0 {
			return fmt.Errorf("Build CPU variant first via CPU-AVX2.cmd")
		}
	}
	if x.warm {
		if e := warmTextures(); e != nil {
			return e
		}
	}
	method := "off"
	if profile == "pfsr" || profile == "fsraa" || opt {
		method = "fsr"
	}
	if profile == "tsr12" {
		method = "tsr"
	}
	workersWanted := profile
	if driver != "" || quality != "" {
		workersWanted = "12"
	}
	if x.workers == "pool" {
		workersWanted = "engine default"
	} else if x.workers == "cores" {
		workersWanted = "8"
	} else if x.workers != "" {
		workersWanted = x.workers
	}
	if driver == "" && quality == "" && profile != "auto" && profile != "7" && profile != "12" {
		return fmt.Errorf("Invalid profile. Enter help for examples.")
	}
	cfg := viewer + "/config.blk"
	backup := cfg + ".lite-backup"
	if bytes(cfg) != 0 || bytes(backup) >= 0 {
		return fmt.Errorf("Expected empty original config.blk and no backup. See README-RU.txt")
	}
	if opt {
		binary, err = prepareAMD(driver)
		if err != nil {
			return err
		}
	}
	payload := ""
	if profile != "auto" && x.workers != "pool" {
		payload = "debug{\n  numWorkThreads:i=" + workersWanted + "\n}\n"
	}
	if parallel {
		payload += "parallel_logic_mode:b=yes\n"
	}
	if quality != "" {
		payload += "video{\n  antialiasing_mode:t=\"tsr\"\n  antialiasing_upscaling:t=\"" + quality + "\"\n}\n"
	}
	if driver != "" {
		payload += nativeConfig(driver, method)
		if bytes(viewer+"/compiledShaders/gameDX12.ps50.shdump.bin") <= 0 && driver == "dx12" {
			say("WARNING: DX12 shader pack missing.")
		}
		if profile == "fsraa" && bytes(viewer+"/windows-x86_64/amd_fidelityfx_loader_dx12.dll") <= 0 && bytes(viewer+"/amd_fidelityfx_loader_dx12.dll") <= 0 {
			say("WARNING: local AMD FSR loader not found. FSR may be unavailable.")
		}
	}
	payload = x.tune(payload)
	if driver != "" {
		say("Request:", request, "workers:", workersWanted, "API:", driver, "AA:", method, "parallel:", parallel)
	}
	if x.queue {
		say("Queue experiment may increase input lag.")
	}
	if x.visibility || x.hzb {
		say("Visibility experiment: check for flicker and missing objects.")
	}
	say("Requested config (not confirmation):\n" + payload)
	if e := os.Rename(cfg, backup); e != nil {
		return e
	}
	defer func() {
		if b, e := os.ReadFile(cfg); e == nil {
			if string(b) != payload {
				e = os.Rename(cfg, fmt.Sprintf("%s/changed-%d.blk", viewer, time.Now().UnixNano()))
			} else {
				e = os.Remove(cfg)
			}
			if e != nil {
				err = e
				return
			}
		} else if !os.IsNotExist(e) {
			err = e
			return
		}
		if e := os.Rename(backup, cfg); e != nil {
			err = e
		}
	}()
	if e := os.WriteFile(cfg, []byte(payload), 0644); e != nil {
		return e
	}
	path, e := filepath.Abs(binary)
	if e != nil {
		return e
	}
	say("Starting East District. Close viewer to return. Profile:", request)
	restore, e := useDump(x.dump, driver)
	if e != nil {
		return e
	}
	defer func() {
		if e := restore(); e != nil {
			err = e
		}
	}()
	start := time.Now()
	before := logs()
	err = runMeasured(path, request, x.workers)
	workers, api, aa := detect(before)
	if opt {
		reportAMD(start, request, api, aa)
	}
	say("Active API:", api, "AA log:", aa, "(? = unverified)")
	if driver != "" && api != strings.ToUpper(driver) {
		say("Requested API not confirmed. Check the viewer log.")
	}
	if method == "fsr" && !strings.Contains(strings.ToLower(aa), "fsr quality=") {
		say("FSR initialization not confirmed.")
	}
	say("Requested:", request, "Pool requested:", workersWanted, "Pool detected:", workers, "Viewer exit:", err)
	log, e := os.OpenFile("runs10.tsv", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if e == nil {
		fmt.Fprintf(log, "%s\t%s\t%s\t%v\t%s\t%s\n", start.Format(time.RFC3339), request, workers, err, api, aa)
		log.Close()
	} else {
		say(e)
	}
	return
}
func main() {
	defer func() {
		if len(os.Args) == 1 {
			say("Press Enter to exit.")
			input.Scan()
		}
	}()
	path, e := os.Executable()
	if e != nil {
		say(e)
		return
	}
	if e = os.Chdir(filepath.Dir(path)); e != nil {
		say(e)
		return
	}
	if bytes("InstallAlly.lock") >= 0 {
		say("Installation locked. See README-RU.txt")
		os.Exit(1)
	}
	lock, e := os.OpenFile("ViewerAlly.lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		say("Viewer locked. See README-RU.txt", e)
		os.Exit(1)
	}
	lock.Close()
	defer os.Remove("ViewerAlly.lock")
	log, e := os.Create("launcher10.log")
	if e != nil {
		say(e)
		return
	}
	defer func() { output = os.Stdout; log.Close() }()
	output = io.MultiWriter(os.Stdout, log)
	say("DagorLab RDNA 1.4 Direct AMD | Windows x64 | No Python")
	if bytes(exe) <= 0 {
		say("Place EastDistrictAlly.exe next to your existing EastDistrict083 folder. No download started.")
		return
	}
	if len(os.Args) == 2 {
		if e = run(os.Args[1]); e != nil {
			say("ERROR", e)
			say("Press Enter to close.")
			input.Scan()
		}
		return
	}
	for {
		say("Controls: amd+16 / vkamd+16 / parallel+16 / vk+16 | options: +gpufx +cpufx +warm +zfp16 +zint8 +fp16 +ao3 +ao2 +int8 +mix +avx2 | help | q")
		if !input.Scan() {
			return
		}
		p := strings.ToLower(strings.TrimSpace(input.Text()))
		if p == "help" {
			say("Base: vk dx11 dx12 parallel fsraa pfsr tsr12 amd vkamd auto 7 12 native t110 t120 uq")
			say("Only vk, parallel, pfsr amd and vkamd accept +queue (latency wait off), +hzb (late depth), +vis (software occlusion off), +pool (engine default) +8 +10 +12 +14 +16 (pool requests), +cores (one logical CPU per physical core).")
			say("Try one change at a time. Example: parallel+10 or pfsr+hzb+queue")
			continue
		}
		if p == "q" {
			return
		}
		if e = run(p); e != nil {
			say("ERROR:", e)
		}
	}
}
