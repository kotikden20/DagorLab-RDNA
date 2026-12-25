//go:build !windows

package main

func busy() bool { return true }
func watch()     {}
