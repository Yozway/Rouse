//go:build !windows

package desktop

func enableDPI() {}

// SendSAS is Windows-only.
func SendSAS() error { return nil }
