import { apiRequest } from './http';
import type { SystemCredentials } from './system';

export interface IPService {
  id: string;
  name: string;
  port: number;
  proto?: string;
  address?: string;
  certificate?: string;
  tlsVersion?: string;
  vrf?: string;
  maxSessions?: number;
  local?: string;
  remote?: string;
  container?: string;
  netns?: string;
  connection?: boolean;
  disabled: boolean;
  dynamic: boolean;
  invalid: boolean;
  editable: boolean;
}

export interface UpdateIPServiceRequest {
  port?: number;
  address?: string;
  certificate?: string;
  tlsVersion?: string;
  vrf?: string;
  maxSessions?: number;
  disabled?: boolean;
}

export async function fetchIPServices(
  creds: SystemCredentials,
  signal?: AbortSignal,
): Promise<IPService[]> {
  const list = await apiRequest<IPService[] | null>('/api/system/services', {
    method: 'GET',
    auth: creds,
    cache: 'no-store',
    signal,
  });
  return list ?? [];
}

export async function updateIPService(
  creds: SystemCredentials,
  nameOrId: string,
  request: UpdateIPServiceRequest,
): Promise<IPService> {
  return apiRequest<IPService>(`/api/system/service/${encodeURIComponent(nameOrId)}`, {
    method: 'PUT',
    auth: creds,
    body: JSON.stringify(request),
  });
}
