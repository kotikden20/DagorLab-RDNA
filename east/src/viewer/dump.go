package main

import (
	"fmt"
	"io"
	"os"
)

const dxDumpPath = viewer + "/compiledShaders/gameDX12.ps50.shdump.bin"

func useDump(name, driver string) (func() error, error) {
	dumpPath := dxDumpPath
	if driver == "vulkan" {
		dumpPath = viewer + "/compiledShaders/gameSpirV.ps50.shdump.bin"
		if name != "" {
			name = "vk-" + name
		}
	}
	savedDump := dumpPath + ".original08"
	if bytes(savedDump) >= 0 {
		return nil, fmt.Errorf("Interrupted run. Close viewer and see README-RU.txt to restore %s", savedDump)
	}
	if name == "" {
		return func() error { return nil }, nil
	}
	if name == "zfp16" || name == "zint8" || name == "vk-zfp16" || name == "vk-zint8" {
		p := "recompiled083/" + name + ".bin"
		sig, e := os.ReadFile(p + ".sha256")
		if e != nil || len(sig) != 64 || sumFile(p) != string(sig) {
			return nil, fmt.Errorf("Missing or invalid %s. Run 16-Build-Z1.cmd", name)
		}
		say("Verified shader package:", name, string(sig))
	}
	f, e := os.Open("recompiled083/" + name + ".bin")
	if e != nil {
		return nil, fmt.Errorf("Missing package. Run 16-Build-Z1.cmd for Z1 or Extra-Profiles.cmd for this API and mode: %w", e)
	}
	defer f.Close()
	t, e := os.CreateTemp(viewer+"/compiledShaders", "lab08-*")
	if e != nil {
		return nil, e
	}
	defer os.Remove(t.Name())
	n, e := io.Copy(t, f)
	closeErr := t.Close()
	if e != nil {
		return nil, e
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if n < 1024 {
		return nil, fmt.Errorf("Invalid shader dump")
	}
	if e = os.Rename(dumpPath, savedDump); e != nil {
		return nil, e
	}
	if e = os.Rename(t.Name(), dumpPath); e != nil {
		if r := os.Rename(savedDump, dumpPath); r != nil {
			return nil, r
		}
		return nil, e
	}
	say("Temporary shader dump:", name)
	return func() error { return os.Rename(savedDump, dumpPath) }, nil
}
