//go:build android

package agent

// On Android these go through the Kotlin UI (see internal/mobile).
func askYesNo(title, text string) bool    { return false }
func showInfo(title, text string)         {}
func askText(title, prompt string) string { return "" }
func notify(title, text string)           {}
func lockScreen() error                   { return errNoUser }
