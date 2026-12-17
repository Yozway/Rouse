//go:build windows

package metrics

import (
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"github.com/yozway/rouse/internal/proto"
)

func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func linuxSysfsGPU() (*proto.GPU, *float64) { return nil, nil }

var (
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procGetSystemPowerSt = kernel32.NewProc("GetSystemPowerStatus")
)

type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

func battery() *proto.Battery {
	var s systemPowerStatus
	r, _, _ := procGetSystemPowerSt.Call(uintptr(unsafe.Pointer(&s)))
	if r == 0 || s.BatteryFlag == 128 || s.BatteryFlag == 255 || s.BatteryLifePercent > 100 {
		return nil
	}
	return &proto.Battery{Pct: float64(s.BatteryLifePercent), Charging: s.ACLineStatus == 1}
}

// CPU temperature comes from Windows' own "Thermal Zone Information"
// performance counter, read in-process through the PDH API: no extra
// software and no PowerShell. It is the firmware (ACPI) temperature, which
// most laptops and some desktops report; where it's missing, none is shown.
var (
	pdh                = syscall.NewLazyDLL("pdh.dll")
	procPdhOpenQuery   = pdh.NewProc("PdhOpenQueryW")
	procPdhAddCounter  = pdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollect     = pdh.NewProc("PdhCollectQueryData")
	procPdhGetArray    = pdh.NewProc("PdhGetFormattedCounterArrayW")
	tzQuery, tzCounter uintptr
	tzReady, tzMissing bool
	tzChecked          time.Time
	tzTemp             *float64
)

const (
	pdhFmtDouble = 0x00000200
	pdhMoreData  = 0x800007D2
)

// pdhItem is PDH_FMT_COUNTERVALUE_ITEM_W on 64-bit Windows.
type pdhItem struct {
	name    *uint16
	cstatus uint32
	_       uint32
	value   float64
}

func windowsCPUTemp() *float64 {
	if tzMissing || unsafe.Sizeof(uintptr(0)) != 8 {
		return nil
	}
	if time.Since(tzChecked) < 5*time.Second {
		return tzTemp
	}
	tzChecked = time.Now()
	if !tzReady {
		if procPdhOpenQuery.Find() != nil {
			tzMissing = true
			return nil
		}
		path, _ := syscall.UTF16PtrFromString(`\Thermal Zone Information(*)\Temperature`)
		if r, _, _ := procPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&tzQuery))); r != 0 {
			tzMissing = true
			return nil
		}
		if r, _, _ := procPdhAddCounter.Call(tzQuery, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&tzCounter))); r != 0 {
			tzMissing = true // this PC has no thermal zones
			return nil
		}
		tzReady = true
	}
	tzTemp = nil
	if r, _, _ := procPdhCollect.Call(tzQuery); r != 0 {
		return nil
	}
	var size, count uint32
	r, _, _ := procPdhGetArray.Call(tzCounter, pdhFmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if uint32(r) != pdhMoreData || size == 0 {
		return nil
	}
	buf := make([]byte, size)
	if r, _, _ := procPdhGetArray.Call(tzCounter, pdhFmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return nil
	}
	items := unsafe.Slice((*pdhItem)(unsafe.Pointer(&buf[0])), count)
	best := 0.0
	for _, it := range items {
		c := it.value - 273.15 // the counter is in kelvin
		if it.cstatus == 0 && c > 5 && c < 125 && c > best {
			best = c
		}
	}
	if best > 0 {
		tzTemp = f(round1(best))
	}
	return tzTemp
}
