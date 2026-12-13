//go:build linux && !android

package metrics

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yozway/rouse/internal/proto"
)

func hideWindow(*exec.Cmd) {}

func windowsCPUTemp() *float64 { return nil }

func readNum(p string) (float64, bool) {
	b, err := os.ReadFile(p)
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	return v, err == nil
}

// linuxSysfsGPU reads AMD/Intel GPU busy % and temperature from sysfs.
func linuxSysfsGPU() (*proto.GPU, *float64) {
	cards, _ := filepath.Glob("/sys/class/drm/card[0-9]")
	for _, c := range cards {
		dev := filepath.Join(c, "device")
		busy, ok := readNum(filepath.Join(dev, "gpu_busy_percent"))
		if !ok {
			continue
		}
		g := &proto.GPU{Name: "GPU", Pct: f(busy)}
		if v, ok := readNum(filepath.Join(dev, "mem_info_vram_used")); ok {
			g.MemUsed = uint64(v)
		}
		if v, ok := readNum(filepath.Join(dev, "mem_info_vram_total")); ok {
			g.MemTotal = uint64(v)
		}
		var temp *float64
		hw, _ := filepath.Glob(filepath.Join(dev, "hwmon", "hwmon*", "temp1_input"))
		if len(hw) > 0 {
			if v, ok := readNum(hw[0]); ok {
				temp = f(v / 1000)
			}
		}
		if b, err := os.ReadFile(filepath.Join(dev, "product_name")); err == nil {
			g.Name = strings.TrimSpace(string(b))
		} else if b, err := os.ReadFile(filepath.Join(dev, "vendor")); err == nil {
			switch strings.TrimSpace(string(b)) {
			case "0x1002":
				g.Name = "AMD GPU"
			case "0x8086":
				g.Name = "Intel GPU"
			}
		}
		return g, temp
	}
	return nil, nil
}

func battery() *proto.Battery {
	sup, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, s := range sup {
		t, _ := os.ReadFile(filepath.Join(s, "type"))
		if strings.TrimSpace(string(t)) != "Battery" {
			continue
		}
		cap, ok := readNum(filepath.Join(s, "capacity"))
		if !ok {
			continue
		}
		st, _ := os.ReadFile(filepath.Join(s, "status"))
		status := strings.TrimSpace(string(st))
		return &proto.Battery{Pct: cap, Charging: status == "Charging" || status == "Full"}
	}
	return nil
}
