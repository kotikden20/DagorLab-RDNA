package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestProfile(t *testing.T) {
	b := []byte("video{\r\n  driver:t=\"auto\"\r\n  antialiasing_mode:t=\"fsr\"\r\n  antialiasing_upscaling:t=\"quality\"\r\n  antialiasing_fgc:i=0\r\n  fpsLimit:i=0\r\n}\r\ndebug{\r\n  numWorkThreads:i=12\r\n}\r\n")
	if p := os.Getenv("TEST_BLK"); p != "" {
		var err error
		b, err = os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, k := range []string{"1", "2", "3", "4", "5", "6", "a", "b"} {
		v := preset(k)
		if len(v) == 0 {
			t.Fatal(k)
		}
		changed, initial, e := patch(b, v)
		if e != nil {
			t.Fatal(e)
		}
		back := map[string]string{}
		for k := range v {
			back[k] = initial[k]
		}
		orig, seen, e := patch(changed, back)
		if e != nil || !bytes.Equal(orig, b) {
			t.Fatal(k, "roundtrip")
		}
		for key, val := range v {
			if seen[key] != val {
				t.Fatal(key)
			}
		}
		if k == "a" || k == "b" {
			if seen[fields[4]] != initial[fields[4]] {
				t.Fatal("workers")
			}
		}
		dir := t.TempDir()
		p := filepath.Join(dir, "config.blk")
		if e = os.WriteFile(p, b, 0600); e != nil {
			t.Fatal(e)
		}
		if e = commit(p, dir, b, changed); e != nil {
			t.Fatal(e)
		}
		restore, e := original(dir)
		if e != nil {
			t.Fatal(e)
		}
		if e = commit(p, dir, changed, restore); e != nil {
			t.Fatal(e)
		}
		result, e := os.ReadFile(p)
		if e != nil || !bytes.Equal(b, result) {
			t.Fatal("restore")
		}
	}
	if _, _, e := patch([]byte("video{\n fpsLimit:i=5\n fpsLimit:i=12\n}\n"), preset("5")); e == nil {
		t.Fatal("duplicate")
	}
}
