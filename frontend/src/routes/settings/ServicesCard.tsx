import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { CircleAlert, Lock, Pencil, Plug, RefreshCw } from 'lucide-react';
import { Alert, AlertDescription } from '@nasnet-community/ui';
import {
  Badge,
  Button,
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  DataTable,
  Inline,
  Skeleton,
  Switch,
  Tooltip,
  useToast,
  type DataTableColumn,
} from '@nasnet/ui';
import {
  fetchIPServices,
  updateIPService,
  type IPService,
  type SystemCredentials,
  type UpdateIPServiceRequest,
} from '../../api';
import { ServiceDialog } from './ServiceDialog';
import {
  PANEL_SSH_SERVICE,
  WEB_SERVICES,
  serviceRows,
  splitAddresses,
  type ServiceRow,
} from './services';

const hintClass = 'text-xs text-muted-foreground';

interface Props {
  creds: SystemCredentials | null;
}

export function ServicesCard({ creds }: Props) {
  const { t } = useTranslation('tools');
  const toast = useToast();
  const [rows, setRows] = useState<ServiceRow[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<ServiceRow | null>(null);
  const [pendingDisable, setPendingDisable] = useState<ServiceRow | null>(null);
  const [toggling, setToggling] = useState<Set<string>>(() => new Set());
  const updateCount = useRef(0);

  const reload = useCallback(
    async (signal?: AbortSignal) => {
      if (!creds) {
        setLoading(false);
        return;
      }
      const updatesBefore = updateCount.current;
      setLoading(true);
      try {
        const services = await fetchIPServices(creds, signal);
        if (updateCount.current === updatesBefore) setRows(serviceRows(services));
        setError(null);
      } catch (err) {
        if (signal?.aborted) return;
        setError(err instanceof Error ? err.message : '');
      }
      setLoading(false);
    },
    [creds],
  );

  useEffect(() => {
    const controller = new AbortController();
    void reload(controller.signal);
    return () => controller.abort();
  }, [reload]);

  const replaceRow = (updated: IPService) => {
    updateCount.current += 1;
    setRows((list) =>
      list.map((row) => (row.id === updated.id ? { ...updated, sessions: row.sessions } : row)),
    );
  };

  const notifyFailed = (row: ServiceRow, err: unknown) =>
    toast.notify({
      title: t('settings.services.toasts.updateFailed', { name: row.name }),
      description: err instanceof Error ? err.message : undefined,
      tone: 'danger',
    });

  const setEnabled = async (row: ServiceRow, enabled: boolean) => {
    if (!creds) return;
    setToggling((prev) => new Set(prev).add(row.id));
    try {
      replaceRow(await updateIPService(creds, row.id, { disabled: !enabled }));
      toast.notify({
        title: enabled
          ? t('settings.services.toasts.enabled', { name: row.name })
          : t('settings.services.toasts.disabled', { name: row.name }),
        tone: 'success',
      });
    } catch (err) {
      notifyFailed(row, err);
    } finally {
      setToggling((prev) => {
        const next = new Set(prev);
        next.delete(row.id);
        return next;
      });
    }
  };

  const saveEdit = async (request: UpdateIPServiceRequest) => {
    if (!creds || !editing) return;
    const target = editing;
    if (Object.keys(request).length === 0) {
      setEditing(null);
      return;
    }
    try {
      replaceRow(await updateIPService(creds, target.id, request));
    } catch (err) {
      notifyFailed(target, err);
      throw err;
    }
    setEditing(null);
    toast.notify({
      title: t('settings.services.toasts.saved', { name: target.name }),
      tone: 'success',
    });
  };

  const disableWarning = (row: ServiceRow) => {
    if (row.name === PANEL_SSH_SERVICE) return t('settings.services.confirmDisable.ssh');
    if (WEB_SERVICES.includes(row.name)) {
      return t('settings.services.confirmDisable.web', { name: row.name });
    }
    return t('settings.services.confirmDisable.description', { name: row.name, port: row.port });
  };

  const confirmDisable = () => {
    const target = pendingDisable;
    setPendingDisable(null);
    if (target) void setEnabled(target, false);
  };

  const columns: DataTableColumn<ServiceRow>[] = [
    {
      key: 'name',
      header: t('settings.services.columns.name'),
      render: (row) => (
        <div className="flex flex-col gap-0.5">
          <Inline $gap="var(--space-xs)">
            <span dir="ltr">{row.name}</span>
            {!row.editable ? (
              <Badge tone="info" title={t('settings.services.lockedHint')}>
                <Lock size={12} aria-hidden /> {t('settings.services.locked')}
              </Badge>
            ) : null}
            {row.invalid ? (
              <Badge tone="warning" title={t('settings.services.invalidHint')}>
                {t('settings.services.invalid')}
              </Badge>
            ) : null}
          </Inline>
          {row.sessions > 0 ? (
            <span className={hintClass}>
              {t('settings.services.sessions', { count: row.sessions })}
            </span>
          ) : null}
        </div>
      ),
      sortValue: (row) => row.name,
    },
    {
      key: 'port',
      header: t('settings.services.columns.port'),
      width: '90px',
      render: (row) => <span dir="ltr">{row.port}</span>,
    },
    {
      key: 'address',
      header: t('settings.services.columns.address'),
      render: (row) => {
        const addresses = splitAddresses(row.address ?? '');
        if (addresses.length === 0) {
          return <span className={hintClass}>{t('settings.services.anywhere')}</span>;
        }
        return <span dir="ltr">{addresses.join(', ')}</span>;
      },
      sortValue: (row) => row.address ?? '',
    },
    {
      key: 'enabled',
      header: t('settings.services.columns.enabled'),
      width: '100px',
      render: (row) => (
        <Switch
          aria-label={t('settings.services.enabledFor', { name: row.name })}
          checked={!row.disabled}
          disabled={!creds || !row.editable || toggling.has(row.id)}
          onCheckedChange={(checked) => {
            if (checked) void setEnabled(row, true);
            else setPendingDisable(row);
          }}
        />
      ),
      sortValue: (row) => !row.disabled,
    },
    {
      key: 'actions',
      header: '',
      sortable: false,
      width: '64px',
      render: (row) => (
        <Tooltip label={t('settings.services.edit')}>
          <Button
            size="sm"
            variant="secondary"
            disabled={!creds || !row.editable || toggling.has(row.id)}
            aria-label={t('settings.services.editFor', { name: row.name })}
            onClick={() => setEditing(row)}
          >
            <Pencil size={14} aria-hidden />
          </Button>
        </Tooltip>
      ),
    },
  ];

  let body: ReactNode;
  if (!creds) {
    body = (
      <Alert variant="destructive">
        <CircleAlert aria-hidden />
        <AlertDescription>{t('common.missingCredentials')}</AlertDescription>
      </Alert>
    );
  } else if (loading && rows.length === 0) {
    body = (
      <div className="flex flex-col gap-2" data-testid="ip-services-skeleton">
        <Skeleton height={36} />
        <Skeleton height={36} />
        <Skeleton height={36} />
      </div>
    );
  } else if (error !== null) {
    body = (
      <Alert variant="destructive">
        <CircleAlert aria-hidden />
        <AlertDescription>
          {t('settings.services.loadFailed')} {error}
        </AlertDescription>
      </Alert>
    );
  } else {
    body = (
      <DataTable
        columns={columns}
        rows={rows}
        rowKey={(row) => row.id}
        emptyMessage={t('settings.services.empty')}
      />
    );
  }

  return (
    <Card data-testid="ip-services">
      <CardHeader className="flex-row items-start justify-between gap-3 max-[768px]:flex-col max-[768px]:items-stretch [&>:first-child]:min-w-0">
        <div>
          <CardTitle>
            <Inline>
              <Plug size={16} aria-hidden /> {t('settings.services.title')}
            </Inline>
          </CardTitle>
          <CardDescription>{t('settings.services.description')}</CardDescription>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <Button
            size="sm"
            variant="secondary"
            onClick={() => {
              void reload();
            }}
            disabled={!creds || loading}
          >
            <RefreshCw size={14} aria-hidden /> {t('common.refresh')}
          </Button>
        </div>
      </CardHeader>

      {body}

      {editing ? (
        <ServiceDialog
          service={editing}
          services={rows}
          onCancel={() => setEditing(null)}
          onSubmit={saveEdit}
        />
      ) : null}

      <ConfirmDialog
        open={!!pendingDisable}
        title={
          pendingDisable
            ? t('settings.services.confirmDisable.title', { name: pendingDisable.name })
            : ''
        }
        description={pendingDisable ? disableWarning(pendingDisable) : undefined}
        confirmLabel={t('settings.services.confirmDisable.confirm')}
        destructive
        onConfirm={confirmDisable}
        onCancel={() => setPendingDisable(null)}
      >
        {pendingDisable && pendingDisable.sessions > 0 ? (
          <p className="m-0 text-sm text-muted-foreground">
            {t('settings.services.confirmDisable.sessions', { count: pendingDisable.sessions })}
          </p>
        ) : null}
      </ConfirmDialog>
    </Card>
  );
}
