package store

import (
	"time"

	"github.com/yozway/rouse/internal/proto"
)

// Point is one downsampled history sample. Nil = unknown.
type Point struct {
	TS      int64    `json:"ts"`
	CPU     *float64 `json:"cpu"`
	Mem     *float64 `json:"mem"`
	TempCPU *float64 `json:"tempCpu"`
	TempGPU *float64 `json:"tempGpu"`
	GPU     *float64 `json:"gpu"`
	NetRx   *float64 `json:"netRx"`
	NetTx   *float64 `json:"netTx"`
	Disk    *float64 `json:"disk"`
	Battery *float64 `json:"battery"`
}

// ToPoint converts a sample to the history form.
func ToPoint(m *proto.Metrics) Point {
	p := Point{TS: m.TS, CPU: m.CPU, TempCPU: m.TempCPU, TempGPU: m.TempGPU}
	if m.MemTotal > 0 {
		v := float64(m.MemUsed) / float64(m.MemTotal) * 100
		p.Mem = &v
	}
	rx, tx := m.NetRx, m.NetTx
	p.NetRx, p.NetTx = &rx, &tx
	if m.GPU != nil {
		p.GPU = m.GPU.Pct
	}
	var used, total uint64
	for _, d := range m.Disks {
		used += d.Used
		total += d.Total
	}
	if total > 0 {
		v := float64(used) / float64(total) * 100
		p.Disk = &v
	}
	if m.Battery != nil {
		v := m.Battery.Pct
		p.Battery = &v
	}
	return p
}

func (s *Store) AddRawMetrics(dev string, m *proto.Metrics) {
	p := ToPoint(m)
	_, _ = s.DB.Exec(`INSERT INTO metrics_raw(device_id,ts,data) VALUES(?,?,?)`, dev, m.TS, js(p))
}

// Rollup aggregates raw samples into 1-minute buckets and prunes old data.
func (s *Store) Rollup(rawKeep, rollKeep time.Duration) {
	_, _ = s.DB.Exec(`INSERT OR REPLACE INTO metrics_1m(device_id,ts,cpu,mem,temp_cpu,temp_gpu,gpu,net_rx,net_tx,disk,battery)
	 SELECT device_id, (ts/60000)*60000 AS b,
	  AVG(json_extract(data,'$.cpu')), AVG(json_extract(data,'$.mem')), MAX(json_extract(data,'$.tempCpu')), MAX(json_extract(data,'$.tempGpu')),
	  AVG(json_extract(data,'$.gpu')), AVG(json_extract(data,'$.netRx')), AVG(json_extract(data,'$.netTx')), AVG(json_extract(data,'$.disk')),
	  AVG(json_extract(data,'$.battery'))
	 FROM metrics_raw WHERE ts >= ? GROUP BY device_id, b`, time.Now().Add(-3*time.Minute).UnixMilli()/60000*60000)
	_, _ = s.DB.Exec(`DELETE FROM metrics_raw WHERE ts<?`, time.Now().Add(-rawKeep).UnixMilli())
	_, _ = s.DB.Exec(`DELETE FROM metrics_1m WHERE ts<?`, time.Now().Add(-rollKeep).UnixMilli())
	_, _ = s.DB.Exec(`DELETE FROM power_events WHERE ts<?`, time.Now().Add(-30*24*time.Hour).UnixMilli())
	_, _ = s.DB.Exec(`DELETE FROM activity WHERE ts<?`, time.Now().Add(-365*24*time.Hour).UnixMilli())
	_, _ = s.DB.Exec(`DELETE FROM alert_events WHERE ts<?`, time.Now().Add(-90*24*time.Hour).UnixMilli())
	_, _ = s.DB.Exec(`DELETE FROM messages WHERE ts<?`, time.Now().Add(-30*24*time.Hour).UnixMilli())
}

// History returns at most ~maxPoints points for the range.
func (s *Store) History(dev string, rng time.Duration, maxPoints int) []Point {
	since := time.Now().Add(-rng).UnixMilli()
	out := []Point{}
	if rng <= time.Hour {
		rows, err := s.DB.Query(`SELECT data FROM metrics_raw WHERE device_id=? AND ts>=? ORDER BY ts`, dev, since)
		if err != nil {
			return out
		}
		defer rows.Close()
		for rows.Next() {
			var d string
			var p Point
			if rows.Scan(&d) == nil {
				unjs(d, &p)
				out = append(out, p)
			}
		}
		return thin(out, maxPoints)
	}
	bucket := rng.Milliseconds() / int64(maxPoints)
	if bucket < 60000 {
		bucket = 60000
	}
	rows, err := s.DB.Query(`SELECT (ts/?)*? AS b, AVG(cpu), AVG(mem), MAX(temp_cpu), MAX(temp_gpu), AVG(gpu), AVG(net_rx), AVG(net_tx), AVG(disk), AVG(battery)
	 FROM metrics_1m WHERE device_id=? AND ts>=? GROUP BY b ORDER BY b`, bucket, bucket, dev, since)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var p Point
		if rows.Scan(&p.TS, &p.CPU, &p.Mem, &p.TempCPU, &p.TempGPU, &p.GPU, &p.NetRx, &p.NetTx, &p.Disk, &p.Battery) == nil {
			out = append(out, p)
		}
	}
	return out
}

func thin(p []Point, max int) []Point {
	if len(p) <= max || max <= 0 {
		return p
	}
	step := float64(len(p)) / float64(max)
	out := make([]Point, 0, max)
	for i := 0.0; int(i) < len(p); i += step {
		out = append(out, p[int(i)])
	}
	return out
}
