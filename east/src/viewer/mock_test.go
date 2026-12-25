//go:build !windows

package main

import "fmt"

func runMeasured(path, profile, option string) error { return fmt.Errorf("Windows only") }
