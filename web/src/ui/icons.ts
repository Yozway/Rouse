// Device icons the user can pick (03 §5). No brand logos.
import { Monitor, Gamepad2, Laptop, Server, Cpu, Smartphone, Tablet, HardDrive, Tv } from 'lucide-preact';

export const deviceIcons = { monitor: Monitor, 'gamepad-2': Gamepad2, laptop: Laptop, server: Server, cpu: Cpu, smartphone: Smartphone, tablet: Tablet, 'hard-drive': HardDrive, tv: Tv } as const;
export const iconLabels: Record<string, string> = { monitor: 'Desktop', 'gamepad-2': 'Gaming PC', laptop: 'Laptop', server: 'Server', cpu: 'Raspberry Pi / small board', smartphone: 'Phone', tablet: 'Tablet', 'hard-drive': 'NAS', tv: 'TV' };

export function guessIcon(platform: string, model = '') {
  if (platform === 'android') return /tablet|tab/i.test(model) ? 'tablet' : 'smartphone';
  if (/raspberry|pi\b/i.test(model)) return 'cpu';
  if (platform === 'darwin') return 'laptop';
  return 'monitor';
}
export function iconFor(name: string, platform = '', model = '') {
  return deviceIcons[(name || guessIcon(platform, model)) as keyof typeof deviceIcons] ?? Monitor;
}
