//go:build !linux

package cmd

// ProtectProcess is only implemented on linux.
func ProtectProcess() error { return nil }
