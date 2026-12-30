import type { IPService } from '../../api';
import { isIPv4, isIPv6 } from '../../utils/validators';

export const PANEL_SSH_SERVICE = 'ssh';
export const PANEL_SSH_PORT = 22;
export const WEB_SERVICES = ['www', 'www-ssl'];

export interface ServiceRow extends IPService {
  sessions: number;
}

export function serviceRows(entries: IPService[]): ServiceRow[] {
  const sessions = new Map<string, number>();
  entries.forEach((entry) => {
    if (entry.dynamic && entry.connection) {
      sessions.set(entry.name, (sessions.get(entry.name) ?? 0) + 1);
    }
  });
  return entries
    .filter((entry) => !entry.dynamic)
    .map((entry) => ({ ...entry, sessions: sessions.get(entry.name) ?? 0 }));
}

export function splitAddresses(value: string): string[] {
  return value
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean);
}

export function isAddressOrPrefix(value: string): boolean {
  if (/\s/.test(value)) return false;
  const [ip, prefix, ...rest] = value.split('/');
  if (!ip || rest.length > 0) return false;
  // The backend's Go parser rejects octets with leading zeros, such as 192.168.001.1.
  if (isIPv4(ip) && /(^|\.)0\d/.test(ip)) return false;
  if (prefix === undefined) return isIPv4(ip) || isIPv6(ip);
  if (!/^\d{1,3}$/.test(prefix)) return false;
  const length = Number(prefix);
  if (isIPv4(ip)) return length <= 32;
  return isIPv6(ip) && length <= 128;
}
