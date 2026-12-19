// Package proto holds the wire types shared by the Hub, the Agent and the
// dashboard. Field names are the JSON contract: change them only together
// with web/src/api/types.ts and bump ProtocolVersion.
package proto

import "encoding/json"

// ProtocolVersion is sent in the agent hello. A Hub accepts agents within ±1.
const ProtocolVersion = 1

// DefaultPort is the Hub and Agent HTTP port.
const DefaultPort = 8765

// Envelope is the generic Agent⇄Hub WebSocket message. T is the type.
type Envelope struct {
	T    string          `json:"t"`
	ID   string          `json:"id,omitempty"`
	Data json.RawMessage `json:"d,omitempty"`
}

// Capabilities says what a device can do right now.
type Capabilities struct {
	Desktop     bool     `json:"desktop"`
	DesktopNote string   `json:"desktopNote,omitempty"`
	Codecs      []string `json:"codecs,omitempty"` // "jpeg", "h264"
	Terminal    bool     `json:"terminal"`
	Files       bool     `json:"files"`
	Power       []string `json:"power"` // subset of sleep, restart, shutdown, lock
	Wake        bool     `json:"wake"`  // can send wake packets for others
	Message     bool     `json:"message"`
	GPU         bool     `json:"gpu"`
	Battery     bool     `json:"battery"`
	Shells      []string `json:"shells,omitempty"`
	// AutoUpdate: this device installs new versions by itself (nil: it can't).
	AutoUpdate *bool `json:"autoUpdate,omitempty"`
}

// Addresses where the agent's own HTTP listener can be reached.
type Addresses struct {
	Tailscale []string `json:"tailscale"`
	LAN       []string `json:"lan"`
	MagicDNS  string   `json:"magicdns,omitempty"`
	Subnets   []string `json:"subnets"` // CIDR of LAN interfaces, for waker selection
	Wired     bool     `json:"wired"`
}

// Privacy settings. They are decided on the device itself; the Hub can only
// make them stricter, never looser (see agent.effectivePolicy).
type Privacy struct {
	AllowControl bool `json:"allowControl"` // desktop, terminal, files, power
	AskConsent   bool `json:"askConsent"`   // prompt the person at the device
	Paused       bool `json:"paused"`       // everything except monitoring is off
}

// Hello is the first message an agent sends after the challenge.
type Hello struct {
	DeviceID     string       `json:"deviceId"`
	Sig          string       `json:"sig"`
	Version      string       `json:"version"`
	Protocol     int          `json:"protocol"`
	Platform     string       `json:"platform"` // windows, linux, darwin, android
	OS           string       `json:"os"`
	Arch         string       `json:"arch"`
	Hostname     string       `json:"hostname"`
	Capabilities Capabilities `json:"capabilities"`
	Addresses    Addresses    `json:"addresses"`
	MACs         []string     `json:"macs"`
	Port         int          `json:"port"`
	Privacy      Privacy      `json:"privacy"`
	Details      *Details     `json:"details,omitempty"`
	IsHub        bool         `json:"isHub"`
}

// Details is the "Details" tab: hardware and OS inventory.
type Details struct {
	OS       string            `json:"os"`
	Kernel   string            `json:"kernel,omitempty"`
	CPUModel string            `json:"cpuModel,omitempty"`
	Cores    int               `json:"cores,omitempty"`
	MemTotal uint64            `json:"memTotal,omitempty"`
	GPUName  string            `json:"gpuName,omitempty"`
	BootTime int64             `json:"bootTime,omitempty"`
	Disks    []DiskInfo        `json:"disks,omitempty"`
	Networks []NetIfInfo       `json:"networks,omitempty"`
	Model    string            `json:"model,omitempty"`
	User     string            `json:"user,omitempty"` // logged-in user
	Displays []Monitor         `json:"displays,omitempty"`
	Extra    map[string]string `json:"extra,omitempty"`
}

type DiskInfo struct {
	Mount string `json:"mount"`
	FS    string `json:"fs,omitempty"`
	Total uint64 `json:"total"`
}

type NetIfInfo struct {
	Name  string   `json:"name"`
	MAC   string   `json:"mac,omitempty"`
	Addrs []string `json:"addrs"`
}

type Monitor struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
	Primary bool   `json:"primary"`
}

// Metrics is one sample. Pointers are null when a value is unknown: never 0.
type Metrics struct {
	TS        int64     `json:"ts"` // unix ms
	CPU       *float64  `json:"cpu"`
	PerCore   []float64 `json:"perCore,omitempty"`
	MemUsed   uint64    `json:"memUsed"`
	MemTotal  uint64    `json:"memTotal"`
	SwapUsed  uint64    `json:"swapUsed,omitempty"`
	SwapTotal uint64    `json:"swapTotal,omitempty"`
	Disks     []Disk    `json:"disks"`
	NetRx     float64   `json:"netRx"` // bytes/s
	NetTx     float64   `json:"netTx"`
	TempCPU   *float64  `json:"tempCpu"`
	TempGPU   *float64  `json:"tempGpu"`
	GPU       *GPU      `json:"gpu,omitempty"`
	Battery   *Battery  `json:"battery,omitempty"`
	Uptime    uint64    `json:"uptime"`
	Procs     int       `json:"procs,omitempty"`
	User      string    `json:"user,omitempty"`
}

type Disk struct {
	Mount string `json:"mount"`
	Used  uint64 `json:"used"`
	Total uint64 `json:"total"`
}

type GPU struct {
	Name     string   `json:"name"`
	Pct      *float64 `json:"pct"`
	MemUsed  uint64   `json:"memUsed"`
	MemTotal uint64   `json:"memTotal"`
}

type Battery struct {
	Pct      float64  `json:"pct"`
	Charging bool     `json:"charging"`
	TempC    *float64 `json:"tempC,omitempty"`
}

// Command sent Hub → Agent ("cmd").
type Command struct {
	Action    string `json:"action"` // power, wake, probe, message, exec, uninstall, update
	Op        string `json:"op,omitempty"`
	MAC       string `json:"mac,omitempty"`
	Broadcast string `json:"broadcast,omitempty"`
	Host      string `json:"host,omitempty"`
	Ports     []int  `json:"ports,omitempty"`
	Title     string `json:"title,omitempty"`
	Text      string `json:"text,omitempty"`
	Shell     string `json:"shell,omitempty"`
	Script    string `json:"script,omitempty"`
	Timeout   int    `json:"timeout,omitempty"` // seconds
	User      string `json:"user,omitempty"`    // who asked (shown in consent prompts)
	On        *bool  `json:"on,omitempty"`      // autoupdate: turn on or off
}

// Result is the agent's answer to a Command.
type Result struct {
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Output string `json:"output,omitempty"`
	Code   int    `json:"code,omitempty"`
}

// Event is an agent-side happening ("session_started", "consent_denied",...).
type Event struct {
	Kind     string `json:"kind"`
	Session  string `json:"session,omitempty"`
	SessKind string `json:"sessKind,omitempty"`
	User     string `json:"user,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// Ticket is the signed authorisation for one direct session on an agent.
type Ticket struct {
	DeviceID  string `json:"dev"`
	Kind      string `json:"kind"` // desktop, terminal, files
	SessionID string `json:"sid"`  // hub login session (for revocation)
	UserName  string `json:"user"`
	Exp       int64  `json:"exp"`
	Nonce     string `json:"n"`
	ReadOnly  bool   `json:"ro,omitempty"` // view-only desktop / read-only files
}

// Revoke drops sessions on an agent. Empty SessionID drops all.
type Revoke struct {
	SessionID string `json:"sid,omitempty"`
	All       bool   `json:"all,omitempty"`
}

// Watch tells the agent how often to sample metrics.
type Watch struct {
	IntervalMS int `json:"interval"`
}

// Policy is the Hub-side policy for a device, pushed on connect and on change.
type Policy struct {
	AllowControl bool     `json:"allowControl"`
	AskConsent   bool     `json:"askConsent"`
	Paused       bool     `json:"paused"`
	FileRoots    []string `json:"fileRoots,omitempty"`
	Name         string   `json:"name"`
}

// TunnelOpen asks the agent to dial back to the Hub for a tunneled session.
type TunnelOpen struct {
	TunnelID string `json:"tunnel"`
	Path     string `json:"path"` // agent-local path, e.g. /api/agent/term?ticket=...
	Method   string `json:"method,omitempty"`
}

// Error is the REST error shape. Message and Hint are shown to people verbatim.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
}
