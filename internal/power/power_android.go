//go:build android

package power

import "errors"

// Android: only lock (through the Accessibility service, via LockHook).
func supported() []string { return []string{"lock"} }

func do(op string) error {
	return errors.New("To lock this phone, turn on Rouse's Accessibility service on it.")
}
