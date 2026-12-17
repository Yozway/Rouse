//go:build windows

package metrics

import (
	"os/exec"
	"strconv"
	"strings"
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

var (
	lhmChecked time.Time
	lhmTemp    *float64
)

// windowsCPUTemp reads LibreHardwareMonitor's WMI namespace if it is running
// (optional integration); otherwise CPU temperature is unavailable.
// Cached for 10 s because PowerShell is slow to start.
func windowsCPUTemp() *float64 {
	// Starting PowerShell costs CPU, so when LibreHardwareMonitor isn't
	// running, only look again every 5 minutes.
	wait := 10 * time.Second
	if lhmTemp == nil {
		wait = 5 * time.Minute
	}
	if !lhmChecked.IsZero() && time.Since(lhmChecked) < wait {
		return lhmTemp
	}
	lhmChecked = time.Now()
	lhmTemp = nil
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		`$s = Get-CimInstance -Namespace root/LibreHardwareMonitor -ClassName Sensor -ErrorAction SilentlyContinue | Where-Object { $_.SensorType -eq 'Temperature' -and ($_.Name -like '*Package*' -or $_.Name -like '*Tctl*' -or $_.Name -like 'Core (Tctl/Tdie)') } | Select-Object -First 1; if ($s) { $s.Value }`)
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64); err == nil && v > 0 {
		lhmTemp = f(round1(v))
	}
	return lhmTemp
}
