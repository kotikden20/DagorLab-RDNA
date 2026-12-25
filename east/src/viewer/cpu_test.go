package main

import (
	"strings"
	"testing"
)

func TestMasks(t *testing.T) {
	for _, cores := range [][]uintptr{{3, 12, 48, 192, 768, 3072, 12288, 49152}, {257, 514, 1028, 2056, 4112, 8224, 16448, 32896}} {
		a, e := selectMask(cores, "16")
		if e != nil || a != 65535 {
			t.Fatal(a, e)
		}
		b, e := selectMask(cores, "cores")
		if e != nil {
			t.Fatal(e)
		}
		for _, m := range cores {
			v := b & m
			if v == 0 || v&(v-1) != 0 {
				t.Fatal(b)
			}
		}
		if strings.Count(cpuHeader(cores), ",") != 16 {
			t.Fatal("columns")
		}
	}
	if _, e := selectMask(nil, "16"); e == nil {
		t.Fatal("empty")
	}
	for _, x := range []string{"parallel+16+8", "parallel+cores+16", "parallel+queue+queue", "fsraa+vis"} {
		if _, e := parseExperiment(x); e == nil {
			t.Fatal(x)
		}
	}
}
