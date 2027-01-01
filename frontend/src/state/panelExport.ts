import type { Router } from '../api';
import { LANGUAGES, type LanguageCode } from '../i18n';
import type { ThemePreference } from './ThemeContext';

const EXPORT_TYPE = 'nasnet-panel-export';
const EXPORT_VERSION = 1;
const THEMES: ThemePreference[] = ['light', 'dark', 'system'];

// Far above any real router list; keeps a wrong pick from being read into memory.
export const MAX_EXPORT_BYTES = 1024 * 1024;

interface ExportedRouter {
  name: string;
  host: string;
  hostname?: string;
}

export interface PanelExport {
  routers: ExportedRouter[];
  preferences: { theme: ThemePreference; language: LanguageCode };
}

const isObject = (value: unknown): value is Record<string, unknown> =>
  !!value && typeof value === 'object' && !Array.isArray(value);

// A host goes into request URLs and headers, so only address characters are accepted.
const isHost = (value: unknown): value is string =>
  typeof value === 'string' && value.length <= 253 && /^[A-Za-z0-9._:[\]-]+$/.test(value);

const isName = (value: unknown): value is string =>
  typeof value === 'string' && value.trim().length > 0 && value.length <= 255;

const hostKey = (host: string) => host.trim().toLowerCase();

export function serializePanelExport(
  routers: Router[],
  preferences: PanelExport['preferences'],
): string {
  return JSON.stringify(
    {
      type: EXPORT_TYPE,
      version: EXPORT_VERSION,
      exportedAt: new Date().toISOString(),
      // Listed one by one, so nothing added to a router later ends up in the file unnoticed.
      routers: routers.map(({ name, host, hostname }) => ({ name, host, hostname })),
      preferences,
    },
    null,
    2,
  );
}

/** Returns null when the text is not a complete, valid export. */
export function parsePanelExport(text: string): PanelExport | null {
  let data: unknown;
  try {
    data = JSON.parse(text);
  } catch {
    return null;
  }
  if (!isObject(data) || data.type !== EXPORT_TYPE || data.version !== EXPORT_VERSION) return null;
  if (!Array.isArray(data.routers) || !isObject(data.preferences)) return null;

  const routers: ExportedRouter[] = [];
  for (const item of data.routers as unknown[]) {
    if (!isObject(item) || !isName(item.name) || !isHost(item.host)) return null;
    if (item.hostname !== undefined && typeof item.hostname !== 'string') return null;
    routers.push({ name: item.name, host: item.host, hostname: item.hostname });
  }

  const theme = THEMES.find(
    (value) => value === (data.preferences as Record<string, unknown>).theme,
  );
  const language = LANGUAGES.find(
    ({ code }) => code === (data.preferences as Record<string, unknown>).language,
  )?.code;
  if (!theme || !language) return null;
  return { routers, preferences: { theme, language } };
}

/**
 * Returns the routers of the file that are not in the list yet. They get new ids, so a file can
 * never be matched with the saved login of another router.
 */
export function newRoutersFrom(file: PanelExport, existing: Router[]): Router[] {
  const known = new Set(existing.map((router) => hostKey(router.host)));
  const now = new Date();
  const added: Router[] = [];
  for (const { name, host, hostname } of file.routers) {
    if (known.has(hostKey(host))) continue;
    known.add(hostKey(host));
    added.push({
      id: `rtr_${now.getTime().toString(36)}_i${added.length + 1}`,
      name,
      host,
      hostname,
      port: 443,
      platform: 'mikrotik',
      status: 'unknown',
      createdAt: now.toISOString(),
    });
  }
  return added;
}
