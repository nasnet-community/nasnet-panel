import React, { useState } from 'react';
import { Globe } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Badge, Card, StatusDot } from '@nasnet/ui';
import {
  fetchNetStatus,
  type NetHostType,
  type NetStatusEntry,
  type SystemCredentials,
} from '../../api';
import { usePolling } from '../../utils/usePolling';
import {
  ICON_CIRCLE,
  NETWORK_CARD,
  NETWORK_CARD_HEADER,
  NETWORK_CARD_TITLE,
  ROW,
  ROW_LIST,
  ROW_NAME,
} from './cardClasses';

const CONNECTIVITY_REFRESH_MS = 10_000;

type LinkState = 'up' | 'partial' | 'down' | 'unknown';

const LINKS = [
  { type: 'foreign', label: 'connectivity.foreign' },
  { type: 'domestic', label: 'connectivity.domestic' },
  { type: 'vpn', label: 'connectivity.vpn' },
] as const satisfies ReadonlyArray<{ type: Exclude<NetHostType, ''>; label: string }>;

const PRESENTATION: Record<
  LinkState,
  {
    dot: 'online' | 'degraded' | 'offline' | 'unknown';
    tone: 'success' | 'warning' | 'danger' | 'neutral';
    badge:
      | 'connectivity.badgeUp'
      | 'connectivity.badgePartial'
      | 'connectivity.badgeDown'
      | 'connectivity.badgeUnknown';
    health:
      | 'connectivity.healthy'
      | 'connectivity.degraded'
      | 'connectivity.warning'
      | 'connectivity.noData';
  }
> = {
  up: {
    dot: 'online',
    tone: 'success',
    badge: 'connectivity.badgeUp',
    health: 'connectivity.healthy',
  },
  partial: {
    dot: 'degraded',
    tone: 'warning',
    badge: 'connectivity.badgePartial',
    health: 'connectivity.degraded',
  },
  down: {
    dot: 'offline',
    tone: 'danger',
    badge: 'connectivity.badgeDown',
    health: 'connectivity.warning',
  },
  unknown: {
    dot: 'unknown',
    tone: 'neutral',
    badge: 'connectivity.badgeUnknown',
    health: 'connectivity.noData',
  },
};

function resolveState(entries: NetStatusEntry[], type: NetHostType): LinkState {
  const matching = entries.filter((e) => e.type === type);
  if (matching.length === 0) return 'unknown';
  if (matching.some((e) => e.status === 'down')) return 'down';
  if (matching.some((e) => e.status === 'partial')) return 'partial';
  if (matching.some((e) => e.status === 'up')) return 'up';
  return 'unknown';
}

export interface ConnectivityCardProps {
  creds: SystemCredentials | null;
}

export const ConnectivityCard: React.FC<ConnectivityCardProps> = React.memo(
  function ConnectivityCardInner({ creds }) {
    const { t } = useTranslation('overview');
    const [entries, setEntries] = useState<NetStatusEntry[]>([]);

    usePolling(
      async () => {
        if (!creds) return;
        const next = await fetchNetStatus(creds).catch((): NetStatusEntry[] => []);
        setEntries(next);
      },
      CONNECTIVITY_REFRESH_MS,
      Boolean(creds),
    );

    return (
      <Card
        className={NETWORK_CARD}
        aria-label={t('connectivity.title')}
        data-testid="connectivity-card"
      >
        <div className={NETWORK_CARD_HEADER}>
          <div className={NETWORK_CARD_TITLE}>
            <div className={ICON_CIRCLE} aria-hidden>
              <Globe size={16} />
            </div>
            {t('connectivity.title')}
          </div>
        </div>
        <div className={ROW_LIST} role="list" aria-label={t('connectivity.listAria')}>
          {LINKS.map(({ type, label }) => {
            const view = PRESENTATION[resolveState(entries, type)];
            return (
              <div key={type} className={ROW} role="listitem" data-testid={`connectivity-${type}`}>
                <StatusDot $status={view.dot} className="flex-none" aria-hidden />
                <span className={ROW_NAME}>{t(label)}</span>
                <Badge tone={view.tone}>{t(view.badge)}</Badge>
                <span className="ms-auto text-sm/normal text-muted-foreground">
                  {t(view.health)}
                </span>
              </div>
            );
          })}
        </div>
      </Card>
    );
  },
);
