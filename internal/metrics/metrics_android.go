//go:build android

package metrics

import (
	"os/exec"

	"github.com/yozway/rouse/internal/proto"
)

// On Android, battery and thermal come from Kotlin through Extra.
func hideWindow(*exec.Cmd)                           {}
func windowsCPUTemp() *float64                       { return nil }
func linuxSysfsGPU() (*proto.GPU, *float64)          { return nil, nil }
func battery() *proto.Battery                        { return nil }
