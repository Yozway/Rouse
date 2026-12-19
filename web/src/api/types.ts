// Wire types. Mirrors internal/store and internal/proto (Go). Keep in sync.
export type Status = 'online' | 'offline' | 'asleep' | 'waking';

export interface Capabilities {
  /** Present when the device can update itself; true when its automatic updates are on. */
  autoUpdate?: boolean;
  desktop: boolean; desktopNote?: string; codecs?: string[]; terminal: boolean; files: boolean;
  power: string[] | null; wake: boolean; message: boolean; gpu: boolean; battery: boolean; shells?: string[];
}
export interface Addresses { tailscale: string[] | null; lan: string[] | null; magicdns?: string; subnets: string[] | null; wired: boolean; }
export interface Privacy { allowControl: boolean; askConsent: boolean; paused: boolean; }
export interface Monitor { index: number; name: string; x: number; y: number; w: number; h: number; primary: boolean; }
export interface Details {
  os: string; kernel?: string; cpuModel?: string; cores?: number; memTotal?: number; gpuName?: string; bootTime?: number;
  disks?: { mount: string; fs?: string; total: number }[]; networks?: { name: string; mac?: string; addrs: string[] }[];
  model?: string; user?: string; displays?: Monitor[]; extra?: Record<string, string>;
}
export interface Metrics {
  ts: number; cpu: number | null; perCore?: number[]; memUsed: number; memTotal: number; swapUsed?: number; swapTotal?: number;
  disks: { mount: string; used: number; total: number }[] | null; netRx: number; netTx: number;
  tempCpu: number | null; tempGpu: number | null; gpu?: { name: string; pct: number | null; memUsed: number; memTotal: number };
  battery?: { pct: number; charging: boolean; tempC?: number }; uptime: number; procs?: number; user?: string;
}
export interface Device {
  /** Set when the device is another Rouse found over Tailscale (no-Hub mode). */
  peer?: string;
  id: string; groupId: string; name: string; icon: string; hostname: string; platform: string; os: string; arch: string; version: string;
  wakeOnly: boolean; isHub: boolean; macs: string[] | null; addresses: Addresses; capabilities: Capabilities; details: Details;
  devicePrivacy: Privacy; port: number; wakeIp: string; wakePorts: number[] | null; tags: string[] | null; notes: string;
  allowControl: boolean; askConsent: boolean; paused: boolean; blocked: boolean; createdAt: number; lastSeen: number;
  metrics: Metrics | null; status: Status; wakingAt?: number; wakedBy?: string; sessions: number; rights: number;
}
export interface User { id: string; username: string; display: string; role: Role; disabled: boolean; hasPin: boolean; createdAt: number; lastLogin: number; }
export type Role = 'owner' | 'admin' | 'operator' | 'viewer';
export interface Session { id: string; userId: string; userName: string; name: string; userAgent: string; ip: string; createdAt: number; lastSeen: number; expiresAt: number; }
export interface Group { id: string; name: string; description: string; createdAt: number; members?: { userId: string; username: string; rights: number }[]; }
export interface Point { ts: number; cpu: number | null; mem: number | null; tempCpu: number | null; tempGpu: number | null; gpu: number | null; netRx: number | null; netTx: number | null; disk: number | null; battery: number | null; }
export interface PowerEvent { ts: number; state: string; }
export interface Activity { id: number; ts: number; userId: string; userName: string; sessionName: string; ip: string; deviceId: string; deviceName: string; action: string; detail: string; result: string; }
export interface Channel { id: string; kind: 'telegram' | 'discord'; name: string; config: Record<string, string>; enabled: boolean; createdAt: number; }
export interface Rule { id: string; name: string; metric: string; op: string; threshold: number; forSeconds: number; devices: 'all' | string[]; channels: string[] | null; enabled: boolean; notifyResolved: boolean; builtin: string; }
export interface AlertEvent { id: number; ruleId: string; deviceId: string; state: 'firing' | 'resolved'; message: string; ts: number; delivered: string; }
export interface Script { id: string; name: string; shell: string; body: string; platforms: string[] | null; createdAt: number; updatedAt: number; }
export interface RunResult { deviceName: string; state: 'pending' | 'running' | 'done' | 'error' | 'offline'; code: number; output: string; error?: string; }
export interface ScriptRun { id: string; scriptId: string; name: string; userName: string; ts: number; results: Record<string, RunResult>; }
export interface Schedule { id: string; name: string; action: string; scriptId: string; devices: string[] | null; days: number; at: string; enabled: boolean; lastRun: number; createdBy: string; }
export interface Message { id: number; deviceId: string; ts: number; fromDevice: boolean; userName: string; text: string; }
/** GET /api/update. error is why the last check failed (checks are retried after 5 min; ?refresh=1 checks now). */
export interface UpdateInfo { latest: string; current: string; enabled?: boolean; checked?: number; error?: string; }
export interface Settings { name: string; publicUrl: string; retentionDays: number; pinFor: string[] | null; quietHours: { enabled: boolean; start: string; end: string }; sessionDays: number; updateCheck: boolean; }
export interface Info { name: string; version: string; https: boolean; needsSetup: boolean; dev: boolean; peer?: boolean; }
export interface AuthResp { token: string; user: User; session: Session; }
export interface EnrollNew { code: string; expiresAt: number; hub: string; hubUrls: string[]; commands: Record<string, string>; deepLink: string; setupFile?: boolean; }
export interface SessionTicket { ticket: string; direct: string[]; tunnel: string; self: boolean; }

// Rights bitmask (internal/store/groups.go).
export const R = { View: 1, Wake: 2, Power: 4, Control: 8, Terminal: 16, Files: 32, Message: 64, Scripts: 128, Manage: 256, All: 511 } as const;
export const RightNames: [number, string][] = [
  [R.View, 'See'], [R.Wake, 'Wake'], [R.Power, 'Power'], [R.Control, 'Remote control'], [R.Terminal, 'Terminal'],
  [R.Files, 'Files'], [R.Message, 'Messages'], [R.Scripts, 'Scripts'], [R.Manage, 'Manage'],
];
export const has = (rights: number, r: number) => (rights & r) === r;
