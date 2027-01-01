import i18n from '../i18n';
import { apiRequest, authorizedFetch, ApiError } from './http';
import { BACKEND_URL } from './config';
import type { SystemCredentials } from './system';

export interface DiagStatusResponse {
  progress: number;
  running: boolean;
  fileSize?: string;
  generateTime?: string;
}

export type CheckName =
  'cable' | 'address' | 'internet' | 'vpn' | 'dns' | 'clock' | 'domesticList' | 'leakGuards';

export type CheckStatus = 'ok' | 'problem' | 'skipped' | 'unknown';

export type FindingCode =
  | 'router.notConfigured'
  | 'clock.wrong'
  | 'wan.disabled'
  | 'wan.noLink'
  | 'wan.wifiDisconnected'
  | 'wan.noAddress'
  | 'wan.oldGateway'
  | 'wan.noInternet'
  | 'wan.starlinkOffline'
  | 'vpn.notRouted'
  | 'vpn.stuck'
  | 'vpn.disconnected'
  | 'vpn.noTraffic'
  | 'dns.notAnswering'
  | 'domesticList.empty'
  | 'leak.vpnTable'
  | 'leak.vpnRouting'
  | 'leak.dns'
  | 'leak.vpnServer';

export interface CheckFinding {
  code: FindingCode;
  check: CheckName;
  severity: 'warning' | 'critical';
  link?: 'foreign' | 'domestic' | 'vpn';
  items?: string[];
  /** Missing when the user has to act. */
  fix?: { interrupts: boolean };
}

/** The root cause is the first finding. */
export interface CheckReport {
  checks: { name: CheckName; status: CheckStatus }[];
  findings: CheckFinding[];
}

export interface LastChecks {
  /** RFC 3339 timestamp. */
  checkedAt: string;
  report: CheckReport;
}

export interface FixOutcome {
  fixed: boolean;
  /** The fix keeps running on the router, so its result is not known yet. */
  started: boolean;
  report: CheckReport;
}

export const DIAG_REPORT_FILENAME = 'nasnet-diagnostic-report.txt';

export async function generateDiag(creds: SystemCredentials): Promise<void> {
  await apiRequest('/api/diag/generate', {
    method: 'POST',
    auth: creds,
  });
}

export async function fetchDiagStatus(
  creds: SystemCredentials,
  signal?: AbortSignal,
): Promise<DiagStatusResponse> {
  return apiRequest<DiagStatusResponse>('/api/diag/status', {
    method: 'GET',
    auth: creds,
    cache: 'no-store',
    signal,
  });
}

export async function deleteDiagFile(creds: SystemCredentials): Promise<void> {
  await apiRequest('/api/diag/file', {
    method: 'DELETE',
    auth: creds,
    cache: 'no-store',
  });
}

export async function fetchDiagReport(creds: SystemCredentials): Promise<string> {
  const response = await authorizedFetch(
    `${BACKEND_URL}/api/diag/download`,
    { method: 'GET', cache: 'no-store' },
    creds,
  );
  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as {
      error?: string;
      message?: string;
    } | null;
    throw new ApiError(
      body?.error ||
        body?.message ||
        i18n.t('api.requestFailed', { ns: 'ui', status: response.status }),
      response.status,
    );
  }
  return response.text();
}

/** The latest check, made by the user or the hourly schedule. Null when there is none yet. */
export async function fetchLastChecks(
  creds: SystemCredentials,
  signal?: AbortSignal,
): Promise<LastChecks | null> {
  const data = await apiRequest<Partial<LastChecks>>('/api/diag/checks', {
    method: 'GET',
    auth: creds,
    cache: 'no-store',
    signal,
  });
  // Without a check the response has no data, and the request then returns its envelope.
  const { checkedAt, report } = data;
  return checkedAt && report ? { checkedAt, report } : null;
}

/** Takes up to 90 seconds. */
export async function runRouterChecks(
  creds: SystemCredentials,
  signal?: AbortSignal,
): Promise<CheckReport> {
  return apiRequest<CheckReport>('/api/diag/checks', { method: 'POST', auth: creds, signal });
}

/** Fixes one finding and checks the router again, which takes up to 4 minutes. */
export async function fixFinding(
  creds: SystemCredentials,
  { code, link }: Pick<CheckFinding, 'code' | 'link'>,
): Promise<FixOutcome> {
  return apiRequest<FixOutcome>('/api/diag/checks/fix', {
    method: 'POST',
    auth: creds,
    body: JSON.stringify({ code, link }),
  });
}
