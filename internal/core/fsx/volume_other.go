//go:build !linux && !windows && !darwin

package fsx

func volume(string) string { return "" }
