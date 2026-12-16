import { useCallback, useEffect, useState } from 'react';
import { ArrowLeftRight, Network } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import {
  Button,
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
  DataTable,
  type DataTableColumn,
  Skeleton,
} from '@nasnet/ui';
import {
  fetchBridgePorts,
  fetchBridges,
  type BridgePortResponse,
  type BridgeResponse,
  type SystemCredentials,
} from '../../api';
import { BridgeChangeDialog } from './BridgeChangeDialog';
import { bridgeDescription, bridgeLabel } from './bridgeTypes';

interface BridgePortsCardProps {
  creds: SystemCredentials | null;
  openForInterface?: string | null;
  onOpenHandled?: () => void;
}

export function BridgePortsCard({ creds, openForInterface, onOpenHandled }: BridgePortsCardProps) {
  const { t } = useTranslation('network');
  const [ports, setPorts] = useState<BridgePortResponse[]>([]);
  const [bridges, setBridges] = useState<BridgeResponse[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [portToChange, setPortToChange] = useState<BridgePortResponse | null>(null);

  const host = creds?.host;
  const username = creds?.username;
  const password = creds?.password;

  const reload = useCallback(async () => {
    if (!host || !username || !password) {
      setPorts([]);
      setBridges([]);
      setLoading(false);
      setError(t('common.missingCredentials'));
      return;
    }
    const full = { host, username, password };
    setError(null);
    const [pResult, bResult] = await Promise.allSettled([
      fetchBridgePorts(full),
      fetchBridges(full),
    ]);
    if (pResult.status === 'fulfilled') {
      setPorts(pResult.value);
    } else {
      setPorts([]);
      setError(
        pResult.reason instanceof Error ? pResult.reason.message : t('bridge.card.loadFailed'),
      );
    }
    setBridges(bResult.status === 'fulfilled' ? bResult.value : []);
    setLoading(false);
  }, [host, username, password, t]);

  useEffect(() => {
    void reload();
  }, [reload]);

  useEffect(() => {
    if (!openForInterface || loading) return;
    const match = ports.find((p) => p.interface === openForInterface);
    if (match) setPortToChange(match);
    onOpenHandled?.();
  }, [openForInterface, loading, ports, onOpenHandled]);

  const columns: DataTableColumn<BridgePortResponse>[] = [
    {
      key: 'interface',
      header: t('bridge.card.columns.interface'),
      render: (r) => <span className="font-mono text-xs">{r.interface}</span>,
    },
    {
      key: 'bridge',
      header: t('bridge.card.columns.bridge'),
      render: (r) => <span>{bridgeLabel(r.bridge)}</span>,
      sortValue: (r) => bridgeLabel(r.bridge),
    },
    {
      key: 'behaviour',
      header: t('bridge.card.columns.behaviour'),
      render: (r) => {
        const description = bridgeDescription(r.bridge, r.comment);
        return description ? (
          <span className="text-sm text-muted-foreground">{description}</span>
        ) : (
          <span className="text-muted-foreground">—</span>
        );
      },
      sortValue: (r) => bridgeDescription(r.bridge, r.comment),
    },
    {
      key: 'actions',
      header: '',
      sortable: false,
      width: '80px',
      render: (r) => (
        <div className="flex justify-end gap-1">
          <Button
            size="sm"
            variant="secondary"
            onClick={() => setPortToChange(r)}
            aria-label={t('bridge.card.changeAria', { interface: r.interface })}
            title={t('bridge.card.changeTitle')}
          >
            <ArrowLeftRight size={14} aria-hidden />
          </Button>
        </div>
      ),
    },
  ];

  return (
    <Card data-testid="bridge-ports">
      <CardHeader>
        <CardTitle>{t('bridge.card.title')}</CardTitle>
        <CardDescription>{t('bridge.card.description')}</CardDescription>
      </CardHeader>
      {error ? (
        <div className="rounded-sm bg-destructive/8 px-3 py-2 text-sm text-destructive">
          {error}
        </div>
      ) : null}
      {loading ? (
        <div data-testid="bridge-ports-skeleton" className="flex flex-col gap-3 px-2 py-3">
          <Skeleton height={14} />
          <Skeleton height={14} />
          <Skeleton height={14} />
        </div>
      ) : ports.length === 0 ? (
        <div className="flex flex-col items-center gap-2 p-6 text-center text-sm text-muted-foreground">
          <Network size={22} aria-hidden className="text-muted-foreground opacity-70" />
          <p>{t('bridge.card.empty')}</p>
        </div>
      ) : (
        <DataTable columns={columns} rows={ports} rowKey={(r) => r.id || r.interface} />
      )}

      {portToChange && creds ? (
        <BridgeChangeDialog
          open
          port={portToChange}
          bridges={bridges}
          creds={creds}
          onClose={() => setPortToChange(null)}
          onChanged={() => {
            void reload();
          }}
        />
      ) : null}
    </Card>
  );
}
