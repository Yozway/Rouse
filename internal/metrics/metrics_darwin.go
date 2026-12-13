//go:build darwin

package metrics

import (
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/yozway/rouse/internal/proto"
)

func hideWindow(*exec.Cmd)                  {}
func windowsCPUTemp() *float64              { return nil }
func linuxSysfsGPU() (*proto.GPU, *float64) { return nil, nil }

var battRe = regexp.MustCompile(`(\d+)%;\s*([a-zA-Z ]+);`)

func battery() *proto.Battery {
	out, err := exec.Command("pmset", "-g", "batt").Output()
	if err != nil {
		return nil
	}
	m := battRe.FindStringSubmatch(string(out))
	if m == nil {
		return nil
	}
	v, _ := strconv.ParseFloat(m[1], 64)
	st := strings.TrimSpace(m[2])
	return &proto.Battery{Pct: v, Charging: st == "charging" || st == "charged" || st == "finishing charge"}
}
