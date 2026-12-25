package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const sdkURL = "https://raw.githubusercontent.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/v2.4.0/Kits/FidelityFX/signedbin/"
const cache = "AMD-SDK240"

var sums = map[string]string{
	"amd_fidelityfx_loader_dx12.dll":   "e2191d3c0828be45eb8affd4e3ec0378f2293adc345b772a7170edcf3b021ecb",
	"amd_fidelityfx_upscaler_dx12.dll": "aad4fccccb29084a655f9a4f9f613bd22c8c03fb4a0f8840148cc6543b4ccace",
	"amd_fidelityfx_loader_vk.dll":     "38a56a01fb3565c0757d9f5c1e4e69de4b65e5f2e5769b323b200dc1f142bab9",
	"amd_fidelityfx_upscaler_vk.dll":   "4a7e895af6e0b615d40a84d59eb8c2b1054ad91cdd0c739567940270d51bdab7"}

func sumFile(p string) string {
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
func getAMD(name string) (string, error) {
	p := filepath.Join(cache, name)
	sum := sums[name]
	if sum == "" {
		return "", fmt.Errorf("Unknown file")
	}
	if sumFile(p) == sum {
		return p, nil
	}
	if bytes(p) >= 0 {
		return "", fmt.Errorf("Invalid SHA-256. Move %s aside before retrying", p)
	}
	if e := os.MkdirAll(cache, 0755); e != nil {
		return "", e
	}
	say("Downloading AMD SDK 2.4.0:", name)
	curl := filepath.Join(os.Getenv("SystemRoot"), "System32", "curl.exe")
	if e := launch(".", curl, "-q", "-fL", "--proto", "=https", "--retry", "3", "-o", p+".part", sdkURL+name); e != nil {
		return "", e
	}
	if sumFile(p+".part") != sum {
		return "", fmt.Errorf("SHA-256 error: %s", name)
	}
	return p, os.Rename(p+".part", p)
}
func prepareAMD(driver string) (string, error) {
	api := "dx12"
	if driver == "vulkan" {
		api = "vk"
	}
	dir := viewer + "/AMD240-" + api
	target := dir + "/dng_scene_viewer-dev.exe"
	names := map[string]string{}
	for _, part := range []string{"loader", "upscaler"} {
		n := "amd_fidelityfx_" + part + "_" + api + ".dll"
		names[n] = n
		if api == "vk" && part == "loader" {
			names["amd_fidelityfx_vk.dll"] = n
		}
	}
	if bytes(dir) < 0 {
		stage, e := os.MkdirTemp(viewer, "amd-stage-*")
		if e != nil {
			return "", e
		}
		defer os.RemoveAll(stage)
		for _, name := range []string{"dng_scene_viewer-dev.exe", "openxr_loader.dll", "D3D12", "amd_fidelityfx_framegeneration_dx12.dll"} {
			src := viewer + "/windows-x86_64/" + name
			if name == "D3D12" {
				if e = os.CopyFS(stage+"/D3D12", os.DirFS(src)); e != nil {
					return "", e
				}
				continue
			}
			b, e := os.ReadFile(src)
			if e != nil {
				return "", e
			}
			if e = os.WriteFile(stage+"/"+name, b, 0755); e != nil {
				return "", e
			}
		}
		for dest, n := range names {
			src, e := getAMD(n)
			if e != nil {
				return "", e
			}
			b, e := os.ReadFile(src)
			if e != nil {
				return "", e
			}
			if e = os.WriteFile(stage+"/"+dest, b, 0644); e != nil {
				return "", e
			}
		}
		if e = os.Rename(stage, dir); e != nil {
			return "", e
		}
	}
	if sumFile(target) != sumFile(exe) || bytes(target) <= 0 || bytes(dir+"/dxgi.dll") >= 0 {
		return "", fmt.Errorf("Unexpected viewer in %s. Move folder aside and retry", dir)
	}
	for dest, n := range names {
		if sumFile(dir+"/"+dest) != sums[n] {
			return "", fmt.Errorf("Wrong %s. Move %s aside and retry", dest, dir)
		}
	}
	say("Verified AMD 2.4.0 binaries. Requested FSR Native AA. Active version and model unknown.")
	return target, nil
}

var msgAMD = regexp.MustCompile("(?i)\\[AMDFSR\\][^\\r\\n\\x00]{1,240}|FSR quality=[0-9]+, w=[0-9]+, h=[0-9]+|using AA method [a-z0-9_]+")

func reportAMD(start time.Time, request, api, aa string) {
	f, e := os.Create("AMD-last.txt")
	if e != nil {
		say(e)
		return
	}
	defer f.Close()
	fmt.Fprintln(f, start.Format(time.RFC3339), request, "Detected API:", api, "AA:", aa)
	fmt.Fprintln(f, "SDK 2.4.0 verified on disk. Requested native AA. Active model unconfirmed. Listed providers are candidates only. Recent log excerpts may include earlier sessions.")
	for p, n := range logs() {
		if n < 1 || !(strings.HasSuffix(p, ".log") || strings.HasSuffix(p, ".clog")) {
			continue
		}
		st, e := os.Stat(p)
		if e != nil || st.ModTime().Before(start) {
			continue
		}
		file, e := os.Open(p)
		if e != nil {
			continue
		}
		if n > 16777216 {
			file.Seek(-16777216, io.SeekEnd)
		}
		b, _ := io.ReadAll(io.LimitReader(file, 16777216))
		file.Close()
		matches := msgAMD.FindAll(b, 80)
		for _, m := range matches {
			fmt.Fprintln(f, strings.ToValidUTF8(string(m), "?"))
		}
	}
	say("See AMD-last.txt. No automatic claim of Lite or 1:1.")
}
