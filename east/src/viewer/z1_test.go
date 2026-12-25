package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestZ1(t *testing.T) {
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	if e := os.Chdir(t.TempDir()); e != nil {
		t.Fatal(e)
	}
	os.MkdirAll(viewer+"/compiledShaders", 0755)
	os.Mkdir("recompiled083", 0755)
	for _, api := range []string{"parallel", "vk", "amd", "vkamd"} {
		for _, mode := range []string{"base", "zfp16", "zint8"} {
			x, e := parseExperiment(api + "+16+gpufx+warm+" + mode)
			if e != nil || !x.warm || x.workers != "16" || x.dump != mode || x.fx != "gpu" {
				t.Fatal(api, mode, e)
			}
			driver, path, n := "dx12", dxDumpPath, mode
			if strings.Contains(api, "vk") {
				driver = "vulkan"
				path = viewer + "/compiledShaders/gameSpirV.ps50.shdump.bin"
				n = "vk-" + mode
			}
			p := "recompiled083/" + n + ".bin"
			data := []byte(strings.Repeat(mode, 2048))
			os.WriteFile(path, []byte("stock"), 0644)
			os.WriteFile(p, data, 0644)
			if mode != "base" {
				if _, e := useDump(mode, driver); e == nil {
					t.Fatal("missing hash accepted")
				}
			}
			os.WriteFile(p+".sha256", []byte(fmt.Sprintf("%x", sha256.Sum256(data))), 0644)
			restore, e := useDump(mode, driver)
			if e != nil {
				t.Fatal(e)
			}
			if sumFile(p) != sumFile(path) {
				t.Fatal("swap")
			}
			if e = restore(); e != nil {
				t.Fatal(e)
			}
			if got, _ := os.ReadFile(path); string(got) != "stock" {
				t.Fatal("restore")
			}
			os.Remove(p + ".sha256")
		}
	}
	if _, e := parseExperiment("amd+16+zfp16+zint8"); e == nil {
		t.Fatal("conflicting modes")
	}
}
