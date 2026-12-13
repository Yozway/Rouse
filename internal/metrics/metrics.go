// Package metrics collects live device stats. Every collector has a short
// timeout, and unknown values are nil (never 0).
package metrics

import (
	"context"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
	"github.com/shirou/gopsutil/v4/sensors"
	"github.com/yozway/rouse/internal/proto"
)

// Extra lets a platform (Android) inject values the Go side can't read.
var Extra func(m *proto.Metrics)

// Collector keeps state between samples (network rates).
type Collector struct {
	mu        sync.Mutex
	lastNet   time.Time
	lastRx    uint64
	lastTx    uint64
	nvidia    string // path to nvidia-smi, "" if absent
	nvChecked bool
	gpuCache  *proto.GPU
	gpuTemp   *float64
	gpuAt     time.Time
}

func New() *Collector { return &Collector{} }

func f(v float64) *float64 { return &v }

// Sample returns one metrics snapshot.
func (c *Collector) Sample() *proto.Metrics {
	c.mu.Lock()
	defer c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	m := &proto.Metrics{TS: time.Now().UnixMilli(), Disks: []proto.Disk{}}

	if pcts, err := cpu.PercentWithContext(ctx, 0, true); err == nil && len(pcts) > 0 {
		var sum float64
		for _, p := range pcts {
			sum += p
		}
		m.CPU = f(round1(sum / float64(len(pcts))))
		m.PerCore = make([]float64, len(pcts))
		for i, p := range pcts {
			m.PerCore[i] = round1(p)
		}
	}
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		m.MemUsed, m.MemTotal = vm.Used, vm.Total
	}
	if sw, err := mem.SwapMemoryWithContext(ctx); err == nil {
		m.SwapUsed, m.SwapTotal = sw.Used, sw.Total
	}
	m.Disks = Disks(ctx)
	if io, err := net.IOCountersWithContext(ctx, true); err == nil {
		var rx, tx uint64
		for _, i := range io {
			if isVirtualIf(i.Name) {
				continue
			}
			rx += i.BytesRecv
			tx += i.BytesSent
		}
		now := time.Now()
		if !c.lastNet.IsZero() && rx >= c.lastRx && tx >= c.lastTx {
			dt := now.Sub(c.lastNet).Seconds()
			if dt > 0 {
				m.NetRx = float64(rx-c.lastRx) / dt
				m.NetTx = float64(tx-c.lastTx) / dt
			}
		}
		c.lastNet, c.lastRx, c.lastTx = now, rx, tx
	}
	if up, err := host.UptimeWithContext(ctx); err == nil {
		m.Uptime = up
	}
	if pids, err := process.PidsWithContext(ctx); err == nil {
		m.Procs = len(pids)
	}
	m.TempCPU = cpuTemp(ctx)
	c.gpu(ctx, m)
	m.Battery = battery()
	if Extra != nil {
		Extra(m)
	}
	return m
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

func isVirtualIf(n string) bool {
	n = strings.ToLower(n)
	for _, p := range []string{"lo", "docker", "veth", "br-", "virbr", "vmnet", "vboxnet", "tailscale", "utun", "loopback"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

// Disks returns real, mounted filesystems.
func Disks(ctx context.Context) []proto.Disk {
	out := []proto.Disk{}
	parts, err := disk.PartitionsWithContext(ctx, false)
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, p := range parts {
		if skipFS(p.Fstype, p.Mountpoint) || seen[p.Device] {
			continue
		}
		seen[p.Device] = true
		u, err := disk.UsageWithContext(ctx, p.Mountpoint)
		if err != nil || u.Total == 0 {
			continue
		}
		out = append(out, proto.Disk{Mount: p.Mountpoint, Used: u.Used, Total: u.Total})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Mount < out[j].Mount })
	return out
}

func skipFS(fs, mount string) bool {
	switch strings.ToLower(fs) {
	case "tmpfs", "devtmpfs", "squashfs", "overlay", "proc", "sysfs", "cgroup", "cgroup2", "devfs", "autofs", "nullfs", "fuse.portal", "efivarfs", "ramfs":
		return true
	}
	if strings.HasPrefix(mount, "/snap/") || strings.HasPrefix(mount, "/boot/efi") || strings.HasPrefix(mount, "/System/Volumes/") && mount != "/System/Volumes/Data" {
		return true
	}
	return false
}

func cpuTemp(ctx context.Context) *float64 {
	if runtime.GOOS == "windows" {
		return windowsCPUTemp()
	}
	temps, err := sensors.TemperaturesWithContext(ctx)
	if err != nil && len(temps) == 0 {
		return nil
	}
	best := -1.0
	for _, t := range temps {
		k := strings.ToLower(t.SensorKey)
		if t.Temperature <= 0 || t.Temperature > 150 {
			continue
		}
		if strings.Contains(k, "coretemp_package") || strings.Contains(k, "k10temp_tctl") || strings.Contains(k, "k10temp_tdie") ||
			strings.Contains(k, "cpu_thermal") || strings.Contains(k, "x86_pkg_temp") || strings.Contains(k, "zenpower") || strings.Contains(k, "soc_thermal") {
			if t.Temperature > best {
				best = t.Temperature
			}
		}
	}
	if best < 0 {
		for _, t := range temps {
			k := strings.ToLower(t.SensorKey)
			if (strings.Contains(k, "coretemp") || strings.Contains(k, "cpu") || strings.Contains(k, "acpitz")) && t.Temperature > best && t.Temperature < 150 {
				best = t.Temperature
			}
		}
	}
	if best < 0 {
		return nil
	}
	return f(round1(best))
}

func (c *Collector) gpu(ctx context.Context, m *proto.Metrics) {
	if time.Since(c.gpuAt) < 1900*time.Millisecond {
		m.GPU, m.TempGPU = c.gpuCache, c.gpuTemp
		return
	}
	c.gpuAt = time.Now()
	if !c.nvChecked {
		c.nvChecked = true
		if p, err := exec.LookPath("nvidia-smi"); err == nil {
			c.nvidia = p
		} else if runtime.GOOS == "windows" {
			for _, p := range []string{`C:\Windows\System32\nvidia-smi.exe`, `C:\Program Files\NVIDIA Corporation\NVSMI\nvidia-smi.exe`} {
				if _, err := exec.LookPath(p); err == nil {
					c.nvidia = p
					break
				}
			}
		}
	}
	c.gpuCache, c.gpuTemp = nil, nil
	if c.nvidia != "" {
		cmd := exec.CommandContext(ctx, c.nvidia, "--query-gpu=utilization.gpu,temperature.gpu,memory.used,memory.total,name", "--format=csv,noheader,nounits")
		hideWindow(cmd)
		if out, err := cmd.Output(); err == nil {
			line := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
			p := strings.Split(line, ",")
			if len(p) >= 5 {
				g := &proto.GPU{Name: strings.TrimSpace(p[4])}
				if v, err := strconv.ParseFloat(strings.TrimSpace(p[0]), 64); err == nil {
					g.Pct = f(v)
				}
				if v, err := strconv.ParseFloat(strings.TrimSpace(p[1]), 64); err == nil {
					c.gpuTemp = f(v)
				}
				if v, err := strconv.ParseUint(strings.TrimSpace(p[2]), 10, 64); err == nil {
					g.MemUsed = v << 20
				}
				if v, err := strconv.ParseUint(strings.TrimSpace(p[3]), 10, 64); err == nil {
					g.MemTotal = v << 20
				}
				c.gpuCache = g
			}
		}
	} else if runtime.GOOS == "linux" {
		c.gpuCache, c.gpuTemp = linuxSysfsGPU()
	}
	m.GPU, m.TempGPU = c.gpuCache, c.gpuTemp
}

// HasGPU reports whether GPU stats are available.
func (c *Collector) HasGPU() bool {
	c.Sample()
	return c.gpuCache != nil
}
