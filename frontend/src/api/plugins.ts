import { BACKEND_URL } from './config';
import { apiRequest } from './http';
import type { SystemCredentials } from './system';

export type PluginCredentials = SystemCredentials;

export interface PluginInfoResponse {
  id: string;
  version: string;
  name: string;
  author: string;
  category: string;
  tagline: string;
  url: string;
  canInstall: boolean;
  icon: string;
  installed: boolean;
  running: boolean;
  installing: boolean;
  failed: boolean;
  installedVersion?: string;
  updateAvailable: boolean;
  needsRepair?: boolean;
  note?: string;
  // Set for installed plugins whose manifest keeps their data on uninstall.
  keepDataOnUninstall?: boolean;
}

export interface GetPluginsResponse {
  containerSupport: boolean;
  plugins: PluginInfoResponse[];
}

export interface InstalledPluginResponse {
  id: string;
  name: string;
}

export type PluginInstallPhase =
  | 'preparing'
  | 'creating_interface'
  | 'creating_mounts'
  | 'running_pre_install_script'
  | 'creating_container'
  | 'pulling'
  | 'starting_container'
  | 'running_post_install_script'
  | 'done'
  | 'error';

export interface InstallPluginResponse {
  id: string;
  pluginId: string;
}

export interface PluginInstallStatusResponse {
  pluginId: string;
  phase: PluginInstallPhase;
  message?: string;
  startedAt?: string;
  containerId?: string;
  interface?: string;
}

export type PluginUpdatePhase =
  | 'checking_version'
  | 'stopping_container'
  | 'repulling'
  | 'starting_container'
  | 'updating_comment'
  | 'done'
  | 'unconfirmed'
  | 'error';

export interface UpdatePluginResponse {
  pluginId: string;
}

export interface PluginUpdateStatusResponse {
  pluginId: string;
  phase: PluginUpdatePhase;
  message?: string;
  startedAt?: string;
  version?: string;
}

export type PluginRepairPhase = 'running' | 'done' | 'error';

export interface RepairPluginResponse {
  pluginIds: string[];
}

export interface PluginRepairStatusResponse {
  pluginId: string;
  phase: PluginRepairPhase;
  message?: string;
  startedAt?: string;
  errors?: string[];
}

export interface UninstallPluginResponse {
  id: string;
  mountLists?: string[];
  interface?: string;
  warnings?: string[];
}

export async function fetchPlugins(
  creds: PluginCredentials,
  signal?: AbortSignal,
): Promise<GetPluginsResponse> {
  return apiRequest<GetPluginsResponse>('/api/plugin/plugins', {
    method: 'GET',
    auth: creds,
    cache: 'no-store',
    signal,
  });
}

export async function fetchInstalledPlugins(
  creds: PluginCredentials,
  signal?: AbortSignal,
): Promise<InstalledPluginResponse[]> {
  return apiRequest<InstalledPluginResponse[]>('/api/plugin/installed', {
    method: 'GET',
    auth: creds,
    cache: 'no-store',
    signal,
  });
}

export function pluginViewUrl(pluginId: string): string {
  return `${BACKEND_URL}/api/plugin/view/${encodeURIComponent(pluginId)}`;
}

export async function installPlugin(
  creds: PluginCredentials,
  id: string,
): Promise<InstallPluginResponse> {
  return apiRequest<InstallPluginResponse>('/api/plugin/install', {
    method: 'POST',
    auth: creds,
    body: JSON.stringify({ id }),
  });
}

export async function fetchPluginInstallStatus(
  creds: PluginCredentials,
  pluginId: string,
  signal?: AbortSignal,
): Promise<PluginInstallStatusResponse> {
  return apiRequest<PluginInstallStatusResponse>(
    `/api/plugin/install/status/${encodeURIComponent(pluginId)}`,
    {
      method: 'GET',
      auth: creds,
      cache: 'no-store',
      signal,
    },
  );
}

export async function updatePlugin(
  creds: PluginCredentials,
  pluginId: string,
): Promise<UpdatePluginResponse> {
  return apiRequest<UpdatePluginResponse>(`/api/plugin/update/${encodeURIComponent(pluginId)}`, {
    method: 'POST',
    auth: creds,
  });
}

export async function fetchPluginUpdateStatus(
  creds: PluginCredentials,
  pluginId: string,
  signal?: AbortSignal,
): Promise<PluginUpdateStatusResponse> {
  return apiRequest<PluginUpdateStatusResponse>(
    `/api/plugin/update/status/${encodeURIComponent(pluginId)}`,
    {
      method: 'GET',
      auth: creds,
      cache: 'no-store',
      signal,
    },
  );
}

export async function repairPlugin(
  creds: PluginCredentials,
  pluginId: string,
): Promise<RepairPluginResponse> {
  return apiRequest<RepairPluginResponse>('/api/plugin/repair', {
    method: 'POST',
    auth: creds,
    body: JSON.stringify({ pluginId }),
  });
}

export async function fetchPluginRepairStatus(
  creds: PluginCredentials,
  pluginId: string,
  signal?: AbortSignal,
): Promise<PluginRepairStatusResponse> {
  return apiRequest<PluginRepairStatusResponse>(
    `/api/plugin/repair/status/${encodeURIComponent(pluginId)}`,
    {
      method: 'GET',
      auth: creds,
      cache: 'no-store',
      signal,
    },
  );
}

// keepData is left out unless the user got a choice, so the backend's default
// for the plugin applies.
export async function uninstallPlugin(
  creds: PluginCredentials,
  name: string,
  keepData?: boolean,
): Promise<UninstallPluginResponse> {
  const query = keepData === undefined ? '' : `?keepData=${keepData}`;
  return apiRequest<UninstallPluginResponse>(
    `/api/plugin/plugin/${encodeURIComponent(name)}${query}`,
    {
      method: 'DELETE',
      auth: creds,
    },
  );
}
