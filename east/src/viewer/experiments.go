package main

import (
	"fmt"
	"strings"
)

type experiment struct {
	dump, fx               string
	warm, avx              bool
	base                   string
	workers                string
	queue, hzb, visibility bool
}

func parseExperiment(raw string) (experiment, error) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(raw)), "+")
	x := experiment{base: parts[0]}
	if len(parts) > 1 && x.base != "vk" && x.base != "parallel" && x.base != "pfsr" && x.base != "amd" && x.base != "vkamd" {
		return x, fmt.Errorf("Modifiers require parallel, pfsr amd or vkamd")
	}
	seen := map[string]bool{}
	for _, option := range parts[1:] {
		if seen[option] {
			return x, fmt.Errorf("Repeated option: %s", option)
		}
		seen[option] = true
		switch option {
		case "warm":
			x.warm = true
		case "avx2":
			x.avx = true
		case "gpufx", "cpufx":
			if x.fx != "" {
				return x, fmt.Errorf("Choose one FX mode")
			}
			x.fx = option[:3]
		case "zfp16", "zint8", "ao2", "ao3", "mix", "base", "fp16", "int8":
			if x.dump != "" {
				return x, fmt.Errorf("Choose one shader build")
			}
			x.dump = option
		case "queue":
			x.queue = true
		case "hzb":
			x.hzb = true
		case "vis":
			x.visibility = true
		case "pool", "8", "10", "12", "14", "16", "cores":
			if x.workers != "" {
				return x, fmt.Errorf("Choose one worker count")
			}
			x.workers = option
		default:
			return x, fmt.Errorf("Unknown modifier %q", option)
		}
	}
	if x.avx && (x.base == "amd" || x.base == "vkamd") {
		return x, fmt.Errorf("AVX2 test excludes AMD test")
	}
	return x, nil
}
func (x experiment) tune(cfg string) string {
	if x.queue {
		cfg = strings.Replace(cfg, "video{\n", "video{\n pufdGpuLatencyWait:b=no\n", 1)
	}
	if x.hzb || x.visibility || x.fx != "" {
		cfg += "graphics{\n"
		if x.fx != "" {
			cfg += " dafx:t=\"" + x.fx + "\"\n"
		}
		if x.hzb {
			cfg += " resolveHZBBeforeDynamic:b=no\n"
		}
		if x.visibility {
			cfg += " sw_occlusion:b=no\n"
		}
		cfg += "}\n"
	}
	return cfg
}
