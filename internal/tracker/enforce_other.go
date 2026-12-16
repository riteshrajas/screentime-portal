//go:build !windows

package tracker

func enforceCloseForegroundApp(expectedProcName string) {}

func enforceLockWorkStation() {}
