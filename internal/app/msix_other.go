//go:build !windows

package app

func isMSIXPackage() bool { return false }
