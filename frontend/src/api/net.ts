import { apiRequest } from './http';
import type { SystemCredentials } from './system';

export type NetHostType = 'foreign' | 'vpn' | 'domestic' | '';

export interface NetStatusEntry {
  host: string;
  status: 'up' | 'partial' | 'down' | 'unknown';
  since: string;
  type: NetHostType;
}

export async function fetchNetStatus(
  creds: SystemCredentials,
  signal?: AbortSignal,
): Promise<NetStatusEntry[]> {
  return apiRequest<NetStatusEntry[]>('/api/net/status', {
    method: 'GET',
    auth: creds,
    cache: 'no-store',
    signal,
  });
}

export type NetLink =
  | 'wan-foreign'
  | 'wan-domestic'
  | 'dns-foreign'
  | 'dns-domestic'
  | 'dns-domestic-alt'
  | 'dns-vpn-primary'
  | 'dns-vpn-backup1'
  | 'dns-vpn-backup2';

export interface NetGraphEvent {
  link: NetLink;
  type: Exclude<NetHostType, ''>;
  state: 'up' | 'down';
  time: string;
}

export async function fetchNetGraph(
  creds: SystemCredentials,
  signal?: AbortSignal,
): Promise<NetGraphEvent[]> {
  return apiRequest<NetGraphEvent[]>('/api/net/graph', {
    method: 'GET',
    auth: creds,
    cache: 'no-store',
    signal,
  });
}
