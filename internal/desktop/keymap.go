package desktop

import "strings"

// Key holds layout-independent codes for one DOM KeyboardEvent.code.
type Key struct {
	Evdev  int    // Linux evdev code (X11 keycode = evdev + 8)
	WinSC  uint16 // Windows set-1 scancode; 0xE0xx = extended
	MacVK  int    // macOS kVK_* code, -1 if none
}

// table: DOM code, evdev, Windows scancode, mac virtual key.
const table = `
Escape 1 0x01 0x35
Digit1 2 0x02 0x12
Digit2 3 0x03 0x13
Digit3 4 0x04 0x14
Digit4 5 0x05 0x15
Digit5 6 0x06 0x17
Digit6 7 0x07 0x16
Digit7 8 0x08 0x1A
Digit8 9 0x09 0x1C
Digit9 10 0x0A 0x19
Digit0 11 0x0B 0x1D
Minus 12 0x0C 0x1B
Equal 13 0x0D 0x18
Backspace 14 0x0E 0x33
Tab 15 0x0F 0x30
KeyQ 16 0x10 0x0C
KeyW 17 0x11 0x0D
KeyE 18 0x12 0x0E
KeyR 19 0x13 0x0F
KeyT 20 0x14 0x11
KeyY 21 0x15 0x10
KeyU 22 0x16 0x20
KeyI 23 0x17 0x22
KeyO 24 0x18 0x1F
KeyP 25 0x19 0x23
BracketLeft 26 0x1A 0x21
BracketRight 27 0x1B 0x1E
Enter 28 0x1C 0x24
ControlLeft 29 0x1D 0x3B
KeyA 30 0x1E 0x00
KeyS 31 0x1F 0x01
KeyD 32 0x20 0x02
KeyF 33 0x21 0x03
KeyG 34 0x22 0x05
KeyH 35 0x23 0x04
KeyJ 36 0x24 0x26
KeyK 37 0x25 0x28
KeyL 38 0x26 0x25
Semicolon 39 0x27 0x29
Quote 40 0x28 0x27
Backquote 41 0x29 0x32
ShiftLeft 42 0x2A 0x38
Backslash 43 0x2B 0x2A
KeyZ 44 0x2C 0x06
KeyX 45 0x2D 0x07
KeyC 46 0x2E 0x08
KeyV 47 0x2F 0x09
KeyB 48 0x30 0x0B
KeyN 49 0x31 0x2D
KeyM 50 0x32 0x2E
Comma 51 0x33 0x2B
Period 52 0x34 0x2F
Slash 53 0x35 0x2C
ShiftRight 54 0x36 0x3C
NumpadMultiply 55 0x37 0x43
AltLeft 56 0x38 0x3A
Space 57 0x39 0x31
CapsLock 58 0x3A 0x39
F1 59 0x3B 0x7A
F2 60 0x3C 0x78
F3 61 0x3D 0x63
F4 62 0x3E 0x76
F5 63 0x3F 0x60
F6 64 0x40 0x61
F7 65 0x41 0x62
F8 66 0x42 0x64
F9 67 0x43 0x65
F10 68 0x44 0x6D
NumLock 69 0x45 0x47
ScrollLock 70 0x46 -1
Numpad7 71 0x47 0x59
Numpad8 72 0x48 0x5B
Numpad9 73 0x49 0x5C
NumpadSubtract 74 0x4A 0x4E
Numpad4 75 0x4B 0x56
Numpad5 76 0x4C 0x57
Numpad6 77 0x4D 0x58
NumpadAdd 78 0x4E 0x45
Numpad1 79 0x4F 0x53
Numpad2 80 0x50 0x54
Numpad3 81 0x51 0x55
Numpad0 82 0x52 0x52
NumpadDecimal 83 0x53 0x41
IntlBackslash 86 0x56 0x0A
F11 87 0x57 0x67
F12 88 0x58 0x6F
NumpadEnter 96 0xE01C 0x4C
ControlRight 97 0xE01D 0x3E
NumpadDivide 98 0xE035 0x4B
PrintScreen 99 0xE037 -1
AltRight 100 0xE038 0x3D
Home 102 0xE047 0x73
ArrowUp 103 0xE048 0x7E
PageUp 104 0xE049 0x74
ArrowLeft 105 0xE04B 0x7B
ArrowRight 106 0xE04D 0x7C
End 107 0xE04F 0x77
ArrowDown 108 0xE050 0x7D
PageDown 109 0xE051 0x79
Insert 110 0xE052 0x72
Delete 111 0xE053 0x75
AudioVolumeMute 113 0xE020 0x4A
AudioVolumeDown 114 0xE02E 0x49
AudioVolumeUp 115 0xE030 0x48
MetaLeft 125 0xE05B 0x37
MetaRight 126 0xE05C 0x36
ContextMenu 127 0xE05D 0x6E
`

// Keys maps DOM code → codes.
var Keys = map[string]Key{}

func init() {
	for _, line := range strings.Split(strings.TrimSpace(table), "\n") {
		f := strings.Fields(line)
		var k Key
		k.Evdev = atoi(f[1])
		k.WinSC = uint16(atoi(f[2]))
		k.MacVK = atoi(f[3])
		Keys[f[0]] = k
	}
	// Aliases some browsers send.
	Keys["OSLeft"] = Keys["MetaLeft"]
	Keys["OSRight"] = Keys["MetaRight"]
}

func atoi(s string) int {
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	base := 10
	if strings.HasPrefix(s, "0x") {
		base = 16
		s = s[2:]
	}
	n := 0
	for _, c := range s {
		var d int
		switch {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'f':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = int(c-'A') + 10
		}
		n = n*base + d
	}
	if neg {
		return -n
	}
	return n
}

// CharKey maps an ASCII character to a DOM code and whether Shift is needed
// (US layout). Used where the OS has no "type this Unicode text" API.
func CharKey(r rune) (code string, shift bool, ok bool) {
	switch {
	case r >= 'a' && r <= 'z':
		return "Key" + strings.ToUpper(string(r)), false, true
	case r >= 'A' && r <= 'Z':
		return "Key" + string(r), true, true
	case r >= '0' && r <= '9':
		return "Digit" + string(r), false, true
	}
	m := map[rune]struct {
		c string
		s bool
	}{
		' ': {"Space", false}, '\n': {"Enter", false}, '\t': {"Tab", false},
		'-': {"Minus", false}, '_': {"Minus", true}, '=': {"Equal", false}, '+': {"Equal", true},
		'[': {"BracketLeft", false}, '{': {"BracketLeft", true}, ']': {"BracketRight", false}, '}': {"BracketRight", true},
		';': {"Semicolon", false}, ':': {"Semicolon", true}, '\'': {"Quote", false}, '"': {"Quote", true},
		'`': {"Backquote", false}, '~': {"Backquote", true}, '\\': {"Backslash", false}, '|': {"Backslash", true},
		',': {"Comma", false}, '<': {"Comma", true}, '.': {"Period", false}, '>': {"Period", true},
		'/': {"Slash", false}, '?': {"Slash", true},
		'!': {"Digit1", true}, '@': {"Digit2", true}, '#': {"Digit3", true}, '$': {"Digit4", true}, '%': {"Digit5", true},
		'^': {"Digit6", true}, '&': {"Digit7", true}, '*': {"Digit8", true}, '(': {"Digit9", true}, ')': {"Digit0", true},
	}
	if v, ok := m[r]; ok {
		return v.c, v.s, true
	}
	return "", false, false
}
