// Turns activity records into plain sentences (03 §6.13).
import type { Activity } from '../api/types';
import { MousePointer2, SquareTerminal, FolderOpen, Power, LogIn, UserPlus, Shield, Bell, Zap, Settings, MessageSquare, MonitorSmartphone, TriangleExclamationPoint, Eye } from 'lucide-preact';

const B = ({ children }: { children: any }) => <b class="strong">{children}</b>;

export function describe(a: Activity) {
  const who = <B>{a.userName || 'Someone'}</B>;
  const dev = a.deviceName ? <B>{a.deviceName}</B> : 'a device';
  const failed = a.result && a.result !== 'ok' ? <span class="danger-text"> · failed{a.result !== 'failed' ? `: ${a.result}` : ''}</span> : null;
  const detail = a.detail ? <span class="muted"> · {a.detail}</span> : null;
  const verbs: Record<string, any> = {
    'session.desktop': <>{who} took control of {dev}{a.detail === 'view only' && ' (view only)'}</>,
    'session.terminal': <>{who} opened a terminal on {dev}</>,
    'session.files': <>{who} opened files on {dev}</>,
    'session.denied': <>{dev}: {a.detail}</>,
    'power.wake': <>{who} woke {dev}{detail}</>,
    'power.wake_failed': <>{dev} didn't wake up within 2 minutes</>,
    'power.lock': <>{who} locked {dev}</>,
    'power.sleep': <>{who} put {dev} to sleep</>,
    'power.restart': <>{who} restarted {dev}</>,
    'power.shutdown': <>{who} shut down {dev}</>,
    'auth.login': <>{who} signed in{a.sessionName && <span class="muted"> on {a.sessionName}</span>}</>,
    'auth.revoke': <>{who} signed out a browser{detail}</>,
    'auth.password_changed': <>{who} changed their password</>,
    'auth.invite_accepted': <>{who} joined the Hub</>,
    'hub.setup': <>{who} set up this Hub</>,
    'device.add': <>{who} added {dev}</>,
    'device.change': <>{who} changed {dev}{detail}</>,
    'device.disconnect': <>{who} <span class="danger-text">disconnected</span> {dev}</>,
    'device.reconnect': <>{who} reconnected {dev}</>,
    'device.remove': <>{who} removed {dev}</>,
    'device.update': <>{who} updated Rouse on {dev}{detail}</>,
    'device.autoupdate': <>{who} changed {dev}{detail}</>,
    'device.error': <>{dev} reported a problem{detail}</>,
    'message.send': <>{who} sent a message to {dev}</>,
    'script.run': <>{who} ran a script on {dev}{detail}</>,
    'enroll.code': <>{who} made an add-device code{detail}</>,
    'user.create': <>{who} added a user{detail}</>,
    'user.invite': <>{who} made an invite link{detail}</>,
    'user.change': <>{who} changed a user{detail}</>,
    'user.delete': <>{who} removed a user{detail}</>,
    'settings.change': <>{who} changed Hub settings{detail}</>,
  };
  if (verbs[a.action]) return <>{verbs[a.action]}{failed}</>;
  if (a.action.startsWith('schedule.')) return <>Schedule ran <B>{a.action.slice(9)}</B> on {dev}{detail}{failed}</>;
  if (a.action.startsWith('alerts.')) return <>{who} changed alerts{detail}</>;
  if (a.action.startsWith('group.')) return <>{who} changed groups{detail}</>;
  if (a.action.startsWith('script.')) return <>{who} changed scripts{detail}</>;
  return <>{who} · {a.action}{a.deviceName && <> · {dev}</>}{detail}{failed}</>;
}

export function activityIcon(a: Activity) {
  const k = a.action;
  if (k === 'session.desktop') return a.detail === 'view only' ? Eye : MousePointer2;
  if (k === 'session.terminal') return SquareTerminal;
  if (k === 'session.files') return FolderOpen;
  if (k.startsWith('power') || k.startsWith('schedule')) return Power;
  if (k.startsWith('auth') || k === 'hub.setup') return LogIn;
  if (k.startsWith('user') || k.startsWith('group')) return UserPlus;
  if (k === 'device.disconnect' || k === 'session.denied') return Shield;
  if (k === 'device.error') return TriangleExclamationPoint;
  if (k.startsWith('device') || k.startsWith('enroll')) return MonitorSmartphone;
  if (k.startsWith('alerts')) return Bell;
  if (k.startsWith('script')) return Zap;
  if (k.startsWith('message')) return MessageSquare;
  return Settings;
}
export const isBad = (a: Activity) => (a.result && a.result !== 'ok') || a.action === 'device.disconnect' || a.action === 'session.denied' || a.action.endsWith('failed') || a.action === 'device.error';
