package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var in = bufio.NewScanner(os.Stdin)

func ask(s string) string {
	fmt.Print(s + " ")
	if !in.Scan() {
		return "q"
	}
	return strings.Trim(strings.TrimSpace(in.Text()), "\"")
}

var fields = []string{"video/driver:t", "video/antialiasing_mode:t", "video/antialiasing_upscaling:t", "video/antialiasing_fgc:i", "debug/numWorkThreads:i", "video/fpsLimit:i", "video/resolution:t", "render/ssaoQuality:i"}
var block = regexp.MustCompile(`^\s*([A-Za-z0-9_]+)\s*\{\s*$`)
var line = regexp.MustCompile(`^(\s*([a-zA-Z0-9_]+:[a-z])\s*=\s*)("[A-Za-z0-9_ .-]*"|-?[0-9]+)(\s*)$`)

func patch(b []byte, v map[string]string) ([]byte, map[string]string, error) {
	lines := strings.Split(string(b), "\n")
	level := ""
	seen := map[string]string{}
	for i, r := range lines {
		if m := block.FindStringSubmatch(r); m != nil {
			if level != "" {
				return nil, nil, fmt.Errorf("nested block at %d", i+1)
			}
			level = m[1]
			continue
		}
		if strings.TrimSpace(r) == "}" {
			if level == "" {
				return nil, nil, fmt.Errorf("unmatched brace")
			}
			level = ""
			continue
		}
		if strings.ContainsAny(r, "{}") {
			return nil, nil, fmt.Errorf("unsupported block at %d", i+1)
		}
		m := line.FindStringSubmatch(r)
		if m == nil {
			continue
		}
		k := level + "/" + m[2]
		if _, ok := v[k]; ok {
			if _, dup := seen[k]; dup {
				return nil, nil, fmt.Errorf("duplicate %s", k)
			}
			lines[i] = m[1] + v[k] + m[4]
		}
		seen[k] = m[3]
	}
	if level != "" {
		return nil, nil, fmt.Errorf("incomplete config")
	}
	for k := range v {
		if _, ok := seen[k]; !ok {
			return nil, nil, fmt.Errorf("missing or unsupported %s", k)
		}
	}
	return []byte(strings.Join(lines, "\n")), seen, nil
}
func preset(k string) map[string]string {
	if k == "a" || k == "b" {
		v := preset(map[string]string{"a": "1", "b": "3"}[k])
		delete(v, fields[4])
		return v
	}
	if k == "5" {
		return map[string]string{fields[5]: "60"}
	}
	if k == "6" {
		return map[string]string{fields[5]: "0"}
	}
	if k != "1" && k != "2" && k != "3" && k != "4" {
		return nil
	}
	aa, w := "\"quality\"", "12"
	if k == "2" || k == "4" {
		w = "16"
	}
	if k == "3" || k == "4" {
		aa = "\"native\""
	}
	return map[string]string{fields[0]: "\"dx12\"", fields[1]: "\"fsr\"", fields[2]: aa, fields[3]: "0", fields[4]: w}
}
func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func save(p string, b []byte) error {
	f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	got, e := os.ReadFile(p)
	if e != nil || !bytes.Equal(got, b) {
		return fmt.Errorf("verification failed %s", p)
	}
	return nil
}
func commit(p, folder string, old, next []byte) error {
	if e := os.MkdirAll(folder, 0700); e != nil {
		return e
	}
	backup := filepath.Join(folder, "original.blk")
	if _, e := os.Stat(backup); os.IsNotExist(e) {
		if e = save(backup, old); e != nil {
			return e
		}
		if e = save(backup+".sha256", []byte(hash(old))); e != nil {
			return e
		}
	}
	if _, e := original(folder); e != nil {
		return e
	}
	bp := filepath.Join(folder, time.Now().Format("20060102-150405.000000000")+".blk")
	if e := save(bp, old); e != nil {
		return e
	}
	fmt.Println("Backup:", bp)
	tmp := p + ".dagorlab-tmp"
	if e := save(tmp, next); e != nil {
		return e
	}
	defer os.Remove(tmp)
	current, e := os.ReadFile(p)
	if e != nil || !bytes.Equal(old, current) {
		return fmt.Errorf("config changed, cancelled")
	}
	if e = os.Rename(tmp, p); e != nil {
		return e
	}
	got, e := os.ReadFile(p)
	if e != nil || !bytes.Equal(got, next) {
		return fmt.Errorf("readback failed, inspect backup")
	}
	return nil
}
func original(folder string) ([]byte, error) {
	p := filepath.Join(folder, "original.blk")
	b, e := os.ReadFile(p)
	if e != nil {
		return nil, e
	}
	sig, e := os.ReadFile(p + ".sha256")
	if e != nil || string(sig) != hash(b) {
		return nil, fmt.Errorf("original backup damaged")
	}
	return b, nil
}
func inspect(dir string) {
	report := "AMD SDK 2.4.0 file comparison only. Active FSR model unknown.\r\n"
	for name, ref := range map[string]string{"amd_fidelityfx_loader_dx12.dll": "e2191d3c0828be45eb8affd4e3ec0378f2293adc345b772a7170edcf3b021ecb", "amd_fidelityfx_upscaler_dx12.dll": "aad4fccccb29084a655f9a4f9f613bd22c8c03fb4a0f8840148cc6543b4ccace"} {
		f, e := os.Open(filepath.Join(dir, "win64", name))
		if e != nil {
			report += name + " unreadable\r\n"
			continue
		}
		h := sha256.New()
		_, e = io.Copy(h, f)
		f.Close()
		s := fmt.Sprintf("%x", h.Sum(nil))
		status := "different"
		if e != nil {
			status = "read error"
		} else if s == ref {
			status = "MATCH"
		}
		report += name + " " + status + " " + s + "\r\n"
	}
	fmt.Print(report)
	if e := os.WriteFile("AMD-check.txt", []byte(report), 0600); e != nil {
		fmt.Println(e)
	}
}
func run() error {
	ex, e := os.Executable()
	if e != nil {
		return e
	}
	if e = os.Chdir(filepath.Dir(ex)); e != nil {
		return e
	}
	dir := `C:\Program Files (x86)\Steam\steamapps\common\War Thunder`
	if len(os.Args) > 1 {
		dir = os.Args[1]
	} else if _, e = os.Stat(filepath.Join(dir, "config.blk")); e != nil {
		dir = ask("War Thunder folder?")
	}
	if strings.EqualFold(filepath.Base(dir), "config.blk") {
		dir = filepath.Dir(dir)
	}
	dir, e = filepath.Abs(dir)
	if e != nil {
		return e
	}
	if _, e = os.Stat(filepath.Join(dir, "win64", "aces.exe")); e != nil {
		return e
	}
	p := filepath.Join(dir, "config.blk")
	folder := filepath.Join("Backups", hash([]byte(strings.ToLower(dir)))[:12])
	fmt.Println("DagorLab WT 0.1 | Steam |", p)
	for {
		b, e := os.ReadFile(p)
		if e != nil {
			return e
		}
		_, current, e := patch(b, nil)
		if e != nil {
			return e
		}
		for _, f := range fields {
			fmt.Println(f, current[f])
		}
		fmt.Println("A Quality / B Native AA (keep CPU setting)\n1 Quality 12   2 Quality 16   3 Native AA 12   4 Native AA 16\n5 Limit 60     6 Unlimited    7 AMD DLL check  8 Monitor\nR Restore entire original   Q Quit")
		k := strings.ToLower(ask("Select:"))
		if k == "q" {
			return nil
		}
		if k == "7" {
			inspect(dir)
			continue
		}
		if k == "8" {
			watch()
			continue
		}
		var next []byte
		if k == "r" {
			next, e = original(folder)
			if e != nil {
				fmt.Println(e)
				continue
			}
			fmt.Println("Restore ALL settings from first backup.")
		} else {
			v := preset(k)
			if v == nil {
				continue
			}
			next, _, e = patch(b, v)
			if e != nil {
				fmt.Println(e)
				continue
			}
			for _, f := range fields {
				if val, ok := v[f]; ok && val != current[f] {
					fmt.Println(f, current[f], "->", val)
				}
			}
		}
		if bytes.Equal(b, next) {
			fmt.Println("Already set.")
			continue
		}
		if ask("Close game and launcher. Type YES to save:") != "YES" {
			continue
		}
		if busy() {
			fmt.Println("Game or launcher detected, or process list unavailable. No changes.")
			continue
		}
		if e = commit(p, folder, b, next); e != nil {
			return e
		}
		fmt.Println("Saved. Start War Thunder normally from Steam.")
	}
}
func main() {
	if e := run(); e != nil {
		fmt.Println("ERROR:", e)
		ask("Enter to close.")
	}
}
