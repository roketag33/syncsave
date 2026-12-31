//go:build !linux && !windows

package fsx

func volume(string) string { return "" }
