import { apiRequest } from './http';
import type { SystemCredentials } from './system';

export type NotificationSeverity = 'info' | 'warning' | 'critical';

export interface AppNotification {
  id: string;
  /** `panel`, or the id of the plugin that sent it. */
  source?: string;
  /** Display name of that plugin. */
  sourceName?: string;
  severity?: NotificationSeverity;
  title: string;
  message: string;
  /** RFC 3339 timestamp. */
  createdAt: string;
  read: boolean;
  /** Names the text, which is translated by it. A plugin's codes are its own. */
  code?: string;
  params?: Record<string, string>;
  /** RFC 3339 timestamp of when the problem went away. */
  resolvedAt?: string;
}

export async function fetchNotifications(
  creds: SystemCredentials,
  signal?: AbortSignal,
): Promise<AppNotification[]> {
  const data = await apiRequest<AppNotification[] | null>('/api/notifications', {
    method: 'GET',
    auth: creds,
    cache: 'no-store',
    skipAuthRedirect: true,
    signal,
  });
  return Array.isArray(data) ? data : [];
}

export async function markNotificationRead(creds: SystemCredentials, id: string): Promise<void> {
  await apiRequest<unknown>(`/api/notifications/${encodeURIComponent(id)}/read`, {
    method: 'POST',
    auth: creds,
  });
}

export async function markAllNotificationsRead(creds: SystemCredentials): Promise<void> {
  await apiRequest<unknown>('/api/notifications/read-all', {
    method: 'POST',
    auth: creds,
  });
}
