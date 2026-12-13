package metrics

import (
	"context"
	"net"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/yozway/rouse/internal/proto"
)

// DetailsExtra lets a platform add inventory (Android model, etc.).
var DetailsExtra func(d *proto.Details)

// CollectDetails gathers the hardware/OS inventory for the Details tab.
func CollectDetails() *proto.Details {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	d := &proto.Details{Extra: map[string]string{}}
	if h, err := host.InfoWithContext(ctx); err == nil {
		d.OS = strings.TrimSpace(h.Platform + " " + h.PlatformVersion)
		if d.OS == "" {
			d.OS = h.OS
		}
		d.Kernel = h.KernelVersion
		d.BootTime = int64(h.BootTime)
		if h.VirtualizationRole == "guest" {
			d.Extra["Virtualization"] = h.VirtualizationSystem
		}
	}
	if ci, err := cpu.InfoWithContext(ctx); err == nil && len(ci) > 0 {
		d.CPUModel = strings.TrimSpace(ci[0].ModelName)
	}
	d.Cores, _ = cpu.CountsWithContext(ctx, true)
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		d.MemTotal = vm.Total
	}
	if parts, err := disk.PartitionsWithContext(ctx, false); err == nil {
		for _, p := range parts {
			if skipFS(p.Fstype, p.Mountpoint) {
				continue
			}
			if u, err := disk.UsageWithContext(ctx, p.Mountpoint); err == nil && u.Total > 0 {
				d.Disks = append(d.Disks, proto.DiskInfo{Mount: p.Mountpoint, FS: p.Fstype, Total: u.Total})
			}
		}
	}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagLoopback != 0 || i.Flags&net.FlagUp == 0 {
			continue
		}
		ni := proto.NetIfInfo{Name: i.Name, MAC: i.HardwareAddr.String()}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			ni.Addrs = append(ni.Addrs, a.String())
		}
		if len(ni.Addrs) > 0 {
			d.Networks = append(d.Networks, ni)
		}
	}
	d.Extra["Go"] = runtime.Version()
	if hn, err := os.Hostname(); err == nil {
		d.Extra["Hostname"] = hn
	}
	if DetailsExtra != nil {
		DetailsExtra(d)
	}
	return d
}
