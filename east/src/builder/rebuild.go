package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const rev = "0ebc89d5d795f3f96324843abf72c5ca7b8555cf"

//go:embed patches/*.patch
var patches embed.FS
var variant, mode string
var vk bool
var log io.Writer = os.Stdout
var root, repo, git string

func say(x ...any)         { fmt.Fprintln(log, x...) }
func exists(p string) bool { _, e := os.Stat(p); return e == nil }
func hash(p string) string {
	f, e := os.Open(p)
	if e != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return ""
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
func run(dir string, out io.Writer, exe string, args ...string) error {
	c := exec.Command(exe, args...)
	c.Dir = dir
	c.Stdout = out
	c.Stderr = out
	if e := c.Run(); e != nil {
		return fmt.Errorf("%s: %w", filepath.Base(exe), e)
	}
	return nil
}
func build(name string) (err error) {
	dir := filepath.Join(repo, "samples/dngSceneViewer/prog/shaders")
	out := filepath.Join(repo, "samples/dngSceneViewer/viewer/compiledShaders")
	if e := os.MkdirAll(out, 0755); e != nil {
		return e
	}
	api, filename := "dx12", "gameDX12.ps50.shdump.bin"
	if vk {
		api, filename = "spirv", "gameSpirV.ps50.shdump.bin"
	}
	bin := filepath.Join(out, filename)
	if exists(bin) {
		backup := bin + ".pre10"
		if exists(backup) {
			return fmt.Errorf("Review interrupted build: %s", backup)
		}
		if e := os.Rename(bin, backup); e != nil {
			return e
		}
		defer func() {
			if e := os.Rename(backup, bin); e != nil {
				err = e
			}
		}()
	}
	path := filepath.Join(root, name+".log")
	f, e := os.Create(path)
	if e != nil {
		return e
	}
	defer f.Close()
	say("Building", name, "- see", path)
	exe := filepath.Join(repo, "tools/dagor_cdk/windows-x86_64/dsc2-"+api+"-dev.exe")
	args := []string{"shaders_" + api + ".blk", "-q", "-shaderOn", "-nodisassembly", "-commentPP", "-codeDumpErr", "-maxVSF", "4096", "-o", "../../../../_output/shaders/dngSceneViewer~" + api}
	if !vk {
		args = append(args, "-wx")
	}
	start := time.Now()
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				var n int64
				if st, se := os.Stat(path); se == nil {
					n = st.Size()
				}
				say(fmt.Sprintf("DSC2 %s running for %s, log bytes %d", name, time.Since(start).Round(time.Second), n))
			}
		}
	}()
	e = run(dir, f, exe, args...)
	close(done)
	<-finished
	if e != nil {
		f.Sync()
		if data, rerr := os.ReadFile(path); rerr == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if strings.Contains(line, "[ERROR]") || strings.Contains(line, "[FATAL") {
					say(line)
					break
				}
			}
		}
		return fmt.Errorf("%w. Check %s", e, path)
	}
	if s, e := os.Stat(bin); e != nil || s.Size() < 1024 {
		return fmt.Errorf("No usable output: %s", bin)
	}
	return os.Rename(bin, "recompiled083/"+name+".bin.tmp")
}
func pair() (err error) {
	if mode == "base" {
		return build(variant)
	}
	patch, e := patches.ReadFile("patches/" + mode + ".patch")
	if e != nil {
		return e
	}
	src := filepath.Join(repo, "prog/gameLibs/render/shaders/gtao.dshl")
	orig, e := os.ReadFile(src)
	if e != nil {
		return fmt.Errorf("Read GTAO source: %w", e)
	}
	lf := bytes.ReplaceAll(orig, []byte("\r\n"), []byte("\n"))
	const expected = "fe52708fe182385fe191aa4b25904cce164ad293c408246ebd8f4becfde84d8d"
	say(fmt.Sprintf("GTAO SHA256 raw=%x LF=%x", sha256.Sum256(orig), sha256.Sum256(lf)))
	if fmt.Sprintf("%x", sha256.Sum256(lf)) != expected {
		return fmt.Errorf("GTAO content mismatch after normalization. No shader was changed: %s", src)
	}
	tmp, e := os.MkdirTemp(root, "patch-test-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	target := filepath.Join(tmp, "prog/gameLibs/render/shaders/gtao.dshl")
	if e = os.MkdirAll(filepath.Dir(target), 0755); e != nil {
		return e
	}
	if e = os.WriteFile(target, lf, 0644); e != nil {
		return e
	}
	p := filepath.Join(tmp, "gtao.patch")
	if e = os.WriteFile(p, patch, 0644); e != nil {
		return e
	}
	if e = run(tmp, log, git, "-c", "core.autocrlf=false", "apply", "--no-index", p); e != nil {
		return e
	}
	changed, e := os.ReadFile(target)
	if e != nil {
		return e
	}
	if bytes.Contains(orig, []byte("\r\n")) {
		say("Windows CRLF detected. Keeping the original line endings.")
		changed = bytes.ReplaceAll(changed, []byte("\n"), []byte("\r\n"))
	}
	say("GTAO verification and test patch succeeded.")
	if hash(src) != fmt.Sprintf("%x", sha256.Sum256(orig)) {
		return fmt.Errorf("Source changed during base compilation")
	}
	defer func() {
		if e := os.WriteFile(src, orig, 0644); e != nil {
			err = e
		}
	}()
	if e = os.WriteFile(filepath.Join(root, "gtao.originalAlly"), orig, 0644); e != nil {
		return e
	}
	if e = os.WriteFile(src, changed, 0644); e != nil {
		return e
	}
	return build(variant)
}
func setup() error {
	var e error
	root, e = filepath.Abs("Build083")
	if e != nil {
		return e
	}
	repo = filepath.Join(root, "Dagor")
	if git, e = getGit(); e != nil {
		return fmt.Errorf("Install Git for Windows and restart InstallAlly.exe")
	}
	if !exists(filepath.Join(repo, ".git")) {
		return fmt.Errorf("Missing Build083/Dagor. Place beside Rebuild083.exe. No downloads started.")
	}
	if e = os.MkdirAll("recompiled083", 0755); e != nil {
		return e
	}
	head := exec.Command(git, "rev-parse", "--verify", "HEAD")
	head.Dir = repo
	if b, e := head.Output(); e != nil || strings.TrimSpace(string(b)) != rev {
		return fmt.Errorf("Expected August 2026 Dagor revision")
	}
	lock := filepath.Join(root, "Precision09.lock")
	f, e := os.OpenFile(lock, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if e != nil {
		return fmt.Errorf("Busy or previous run interrupted: %w", e)
	}
	f.Close()
	defer os.Remove(lock)
	if e = pair(); e != nil {
		return e
	}
	dst := "recompiled083/" + variant + ".bin"
	if mode != "base" {
		base := "recompiled083/base.bin"
		if vk {
			base = "recompiled083/vk-base.bin"
		}
		if exists(base) && hash(dst+".tmp") == hash(base) {
			return fmt.Errorf("Identical to base, rebuild not confirmed")
		}
	}
	for _, other := range []string{"fp16", "int8", "ao2", "ao3", "zfp16", "zint8"} {
		if vk {
			other = "vk-" + other
		}
		if other != variant && hash(dst+".tmp") == hash("recompiled083/"+other+".bin") {
			return fmt.Errorf("Identical to %s, check cache", other)
		}
	}
	return os.Rename(dst+".tmp", dst)
}
func buildOne(name string, resume bool) error {
	variant = name
	vk = strings.HasPrefix(name, "vk-")
	mode = strings.TrimPrefix(name, "vk-")
	file := "recompiled083/" + name + ".bin"
	sig := file + ".sha256"
	if saved, e := os.ReadFile(sig); resume && e == nil && len(saved) == 64 && string(saved) == hash(file) {
		say("Verified cached output:", file)
		return nil
	}
	if err := setup(); err != nil {
		return err
	}
	sum := hash(file)
	if sum == "" {
		return fmt.Errorf("Cannot verify %s", file)
	}
	if e := os.WriteFile(sig, []byte(sum), 0644); e != nil {
		return e
	}
	base := "parallel"
	if vk {
		base = "vk"
	}
	say("Build completed. Run", base+"+pool+"+mode)
	return nil
}

var seven, curl string

func tools(url, sum string) error {
	f := filepath.Join(root, filepath.Base(url))
	cached := filepath.Join("Build08", filepath.Base(url))
	if hash(cached) == sum {
		f, _ = filepath.Abs(cached)
		say("Reuse verified archive", f)
	}
	if !exists(f) {
		say("Downloading", url)
		if e := run(root, log, curl, "-fL", "--retry", "3", "-o", f+".part", url); e != nil {
			return e
		}
		if hash(f+".part") != sum {
			return fmt.Errorf("SHA-256 mismatch: %s.part", f)
		}
		if e := os.Rename(f+".part", f); e != nil {
			return e
		}
	}
	if hash(f) != sum {
		return fmt.Errorf("SHA-256 mismatch: %s", f)
	}
	return run(root, log, seven, "x", f, "-o"+repo, "-aoa", "-y")
}
func sources() error {
	var e error
	root, e = filepath.Abs("Build083")
	if e != nil {
		return e
	}
	repo = filepath.Join(root, "Dagor")
	if git, e = getGit(); e != nil {
		return fmt.Errorf("Install Git for Windows and restart InstallAlly.exe")
	}
	if curl, e = exec.LookPath("curl.exe"); e != nil {
		return e
	}
	seven = filepath.Join(os.Getenv("ProgramFiles"), "7-Zip", "7z.exe")
	if !exists(seven) {
		if seven, e = exec.LookPath("7z.exe"); e != nil {
			return fmt.Errorf("Install 7-Zip x64 and restart InstallAlly.exe")
		}
	}
	for _, d := range []string{root, "recompiled083"} {
		if e = os.MkdirAll(d, 0755); e != nil {
			return e
		}
	}
	if !exists(filepath.Join(repo, ".git")) {
		if exists(repo) {
			return fmt.Errorf("Unexpected existing folder: %s", repo)
		}
		if e = run(root, log, git, "init", repo); e != nil {
			return e
		}
	}
	for _, kv := range [][]string{{"core.autocrlf", "false"}, {"core.longpaths", "true"}} {
		if e = run(repo, log, git, "config", kv[0], kv[1]); e != nil {
			return e
		}
	}
	head := exec.Command(git, "rev-parse", "--verify", "HEAD")
	head.Dir = repo
	if b, e := head.Output(); e != nil {
		say("Fetching Dagor sources...")
		if e = run(repo, log, git, "fetch", "--progress", "--depth=1", "https://github.com/GaijinEntertainment/DagorEngine.git", rev); e != nil {
			return e
		}
		if e = run(repo, log, git, "checkout", "--detach", rev); e != nil {
			return e
		}
	} else if strings.TrimSpace(string(b)) != rev {
		return fmt.Errorf("Wrong Dagor revision in %s", repo)
	}
	if e = tools("https://dagorenginedata.cdn.gaijin.net/head-2026.08.01/tools-base.7z", "3a4e9e65b9a5c5dc08ade185b30e7553f0435c653208fc10817b53c7aabe5c5e"); e != nil {
		return e
	}
	if e = tools("https://dagorenginedata.cdn.gaijin.net/rel-0ebc89d5d795f3f96324843abf72c5ca7b8555cf/tools-prebuilt-windows-x86_64.7z", "8862ba4b51d9cece8c1be3db58c064ea28ab1b865336fc863e9ffe3068d360a3"); e != nil {
		return e
	}
	return nil
}

const viewer = "EastDistrict083/samples/dngSceneViewer/viewer"
const exe = viewer + "/windows-x86_64/dng_scene_viewer-dev.exe"
const archive = "dngSceneViewer083.7z"
const size = 2142077410
const url = "https://dagorenginedata.cdn.gaijin.net/head-2026.08.01/dngSceneViewer.7z"

func length(p string) int64 {
	s, e := os.Stat(p)
	if e != nil {
		return -1
	}
	return s.Size()
}
func scene() error {
	if length(exe) > 0 && length("EastDistrict083/ready.txt") >= 0 {
		return nil
	}
	if length("EastDistrict083") >= 0 {
		return fmt.Errorf("Incomplete installation. Rename EastDistrict083 folder and retry. Keep the archive.")
	}
	seven, _ := exec.LookPath("7z.exe")
	for _, d := range []string{"ProgramW6432", "ProgramFiles", "ProgramFiles(x86)"} {
		if seven == "" && os.Getenv(d) != "" {
			p := filepath.Join(os.Getenv(d), "7-Zip", "7z.exe")
			if length(p) > 0 {
				seven = p
			}
		}
	}
	if seven == "" {
		return fmt.Errorf("Please install 7-Zip x64 from https://7-zip.org/ and restart")
	}
	if length(archive) < 0 {
		tmp := archive + ".part"
		if length("dngSceneViewer083.part") > 0 && length(tmp) < 0 {
			if e := os.Rename("dngSceneViewer083.part", tmp); e != nil {
				return e
			}
		}
		say("Gaijin East District: 2.14 GB download. Allow 5.1 GB free disk space.")
		if length(tmp) != size {
			curl := filepath.Join(os.Getenv("SystemRoot"), "System32", "curl.exe")
			if e := run(".", log, curl, "-fL", "--retry", "3", "-C", "-", "-o", tmp, url); e != nil {
				return fmt.Errorf("Download failed (%w). Retry or save manually beside launcher: %s", e, url)
			}
		}
		if length(tmp) != size {
			return fmt.Errorf("Wrong partial download size. Rename %s and retry", tmp)
		}
		if e := os.Rename(tmp, archive); e != nil {
			return e
		}
	}
	if length(archive) != size {
		return fmt.Errorf("Unexpected archive size: %d. Expected %d", length(archive), size)
	}
	say("Verifying East District SHA-256...")
	if hash(archive) != sceneSHA {
		return fmt.Errorf("Wrong SHA-256. Move %s aside and retry", archive)
	}
	say("Extracting East District...")
	if e := run(".", log, seven, "x", archive, "-oEastDistrict083.staging", "-aoa", "-y"); e != nil {
		return fmt.Errorf("7-Zip: %w. Check free space and archive", e)
	}
	if length(strings.Replace(exe, "083/", "083.staging/", 1)) <= 0 {
		return fmt.Errorf("Viewer not found: %s", exe)
	}

	if e := os.WriteFile("EastDistrict083.staging/ready.txt", []byte("East District x64"), 0644); e != nil {
		return e
	}
	return os.Rename("EastDistrict083.staging", "EastDistrict083")
}

const sceneSHA = "59f4e5e7ae85b97af1ad4ad6c9d1c0043a2c46bfc02a5e6915a4726ba2ab1ccc"

func getGit() (string, error) {
	g, e := exec.LookPath("git.exe")
	if e == nil {
		return g, nil
	}
	for _, d := range []string{os.Getenv("ProgramFiles"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")} {
		p := filepath.Join(d, "Git", "cmd", "git.exe")
		if filepath.IsAbs(p) && exists(p) {
			return p, nil
		}
	}
	return "", e
}
func install() error {
	if exists("ViewerAlly.lock") {
		return fmt.Errorf("Close viewer first")
	}
	if !exists("EastDistrictAlly.exe") {
		return fmt.Errorf("Extract the entire ZIP to a writable folder first")
	}
	if exists("Build083/Precision09.lock") {
		return fmt.Errorf("Build locked. See README-RU.txt")
	}
	say("[1/3] Dagor source and Windows shader tools")
	if e := sources(); e != nil {
		return e
	}
	say("[2/3] East District viewer")
	if e := scene(); e != nil {
		return e
	}
	if length(viewer+"/config.blk") != 0 {
		return fmt.Errorf("Expected empty viewer/config.blk. Check backup before proceeding")
	}
	if length(viewer+"/compiledShaders/gameSpirV.ps50.shdump.bin") != 17366376 || exists(viewer+"/compiledShaders/gameSpirV.ps50.shdump.bin.original08") {
		return fmt.Errorf("Check original Vulkan dump. See README-RU.txt")
	}
	jobs := []string{"vk-base", "vk-fp16", "vk-ao3", "vk-ao2"}
	z1 := []string{"vk-base", "vk-zfp16", "vk-zint8", "base", "zfp16", "zint8"}
	if len(os.Args) > 1 && os.Args[1] == "z1" {
		jobs = z1
	}
	if len(os.Args) > 1 && os.Args[1] == "full" {
		jobs = append(jobs, "vk-int8", "vk-mix", "base", "fp16", "int8", "mix", "ao3", "ao2", "vk-zfp16", "vk-zint8", "zfp16", "zint8")
	}
	if len(os.Args) > 1 && os.Args[1] == "dxao" {
		jobs = []string{"base", "ao3", "ao2"}
	}
	for i, j := range jobs {
		say(fmt.Sprintf("[3/3] Shader %d/%d %s", i+1, len(jobs), j))
		if e := buildOne(j, true); e != nil {
			return e
		}

	}
	return nil
}
func start() error {
	p, e := os.Executable()
	if e != nil {
		return e
	}
	if e = os.Chdir(filepath.Dir(p)); e != nil {
		return e
	}
	l, e := os.OpenFile("InstallAlly.lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return fmt.Errorf("Installation locked. See README-RU.txt: %w", e)
	}
	l.Close()
	defer os.Remove("InstallAlly.lock")
	f, e := os.Create("InstallAlly.log")
	if e != nil {
		return e
	}
	defer f.Close()
	log = io.MultiWriter(os.Stdout, f)
	say("DagorLab RDNA 1.4 | offline demo | Git and 7-Zip required")
	if e = install(); e != nil {
		say("ERROR", e)
		return e
	}
	if len(os.Args) > 1 && os.Args[1] == "z1" {
		say("READY. Start 17-DX12-ZFP16.cmd or 18-DX12-ZINT8.cmd.")
	} else {
		say("READY. Run 1-FP16.cmd or 2-AO3.cmd.")
	}
	return nil
}
func main() {
	e := start()
	if e != nil {
		fmt.Println(e)
	}
	fmt.Println("Press Enter to close.")
	fmt.Scanln()
	if e != nil {
		os.Exit(1)
	}
}
