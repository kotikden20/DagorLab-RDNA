package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Read only existing texture packs. Retention and eviction are up to Windows.
func warmTextures() error {
	var paths []string
	err := filepath.WalkDir(viewer, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() && d.Type().IsRegular() && strings.HasSuffix(strings.ToLower(p), ".dxp.bin") {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return fmt.Errorf("No texture packs matched *.dxp.bin")
	}
	rank := func(s string) int {
		r := 0
		if strings.Contains(s, "-hq.") || strings.Contains(s, "content.hq") {
			r += 2
		}
		if !strings.Contains(s, "east_district") {
			r++
		}
		return r
	}
	sort.SliceStable(paths, func(i, j int) bool { return rank(paths[i]) < rank(paths[j]) })
	start := time.Now()
	var total int64
	const limit = 1024 << 20
	buf := make([]byte, 1<<20)
	for _, p := range paths {
		if total >= limit {
			break
		}
		f, e := os.Open(p)
		if e != nil {
			return e
		}
		n, e := io.CopyBuffer(writerOnly{io.Discard}, io.LimitReader(f, limit-total), buf)
		f.Close()
		if e != nil {
			return e
		}
		total += n
	}
	say(fmt.Sprintf("Texture file pre-read: %.1f MiB in %.2f s (Windows file cache)", float64(total)/1048576, time.Since(start).Seconds()))
	return nil
}

type writerOnly struct{ io.Writer }
