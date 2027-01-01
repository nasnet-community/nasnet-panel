import { cn } from '@nasnet-community/ui';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLanguage } from '../../state/LanguageContext';
import { DEFAULT_COUNTRY, countryFlag, countryName } from '../settings/schedule';
import { MapPin, Pencil, Plus, Settings, Trash2 } from 'lucide-react';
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
  useToast,
  type DataTableColumn,
} from '@nasnet/ui';
import {
  addDomesticAddress,
  deleteDomesticAddress,
  ApiError,
  domesticAddressConflict,
  fetchDomesticAddresses,
  fetchDomesticCountry,
  updateDomesticAddress,
  type DomesticAddress,
  type DomesticAddressConflict,
  type FirewallCredentials,
  type UpdateDomesticAddressRequest,
} from '../../api';
import { DomesticAddressDialog } from './DomesticAddressDialog';

interface Props {
  creds: FirewallCredentials | null;
  onOpenSettings: () => void;
}

export function DomesticAddressCard({ creds, onOpenSettings }: Props) {
  const { t } = useTranslation('network');
  const { language } = useLanguage();
  const toast = useToast();
  const [country, setCountry] = useState<string | null>(null);
  const [entries, setEntries] = useState<DomesticAddress[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<DomesticAddress | null>(null);
  const [pendingDelete, setPendingDelete] = useState<DomesticAddress | null>(null);
  const [deleting, setDeleting] = useState(false);
  // Blocks a second confirm click that lands before `deleting` re-renders.
  const deletingRef = useRef(false);

  // Bumped when the credentials change or the card unmounts, so a load that is still
  // in flight for the previous router cannot overwrite the current list.
  const generationRef = useRef(0);
  useEffect(
    () => () => {
      generationRef.current += 1;
    },
    [creds],
  );

  useEffect(() => {
    setCountry(null);
    if (!creds) return;
    const controller = new AbortController();
    fetchDomesticCountry(creds, controller.signal)
      .then((res) => setCountry(res.country.toUpperCase()))
      .catch((err: unknown) => {
        // Backends that cannot report the country still download the default one.
        if (err instanceof ApiError && err.status === 404) setCountry(DEFAULT_COUNTRY);
      });
    return () => controller.abort();
  }, [creds]);

  const reloadList = useCallback(async () => {
    if (!creds) return;
    const generation = generationRef.current;
    try {
      const list = await fetchDomesticAddresses(creds);
      if (generation !== generationRef.current) return;
      setEntries(list);
      setError(null);
    } catch (err) {
      if (generation !== generationRef.current) return;
      setError(err instanceof Error ? err.message : t('firewall.domestic.loadFailed'));
    }
  }, [creds, t]);

  useEffect(() => {
    if (!creds) {
      setLoading(false);
      return;
    }
    setLoading(true);
    void reloadList().finally(() => setLoading(false));
  }, [creds, reloadList]);

  const describeConflict = ({ address, conflict, reason }: DomesticAddressConflict): string => {
    const range = address.includes('/') && !address.endsWith('/32');
    switch (reason) {
      case 'unspecified':
        return range
          ? t('firewall.domestic.reserved.unspecifiedRange', { address, conflict })
          : t('firewall.domestic.reserved.unspecified', { conflict });
      case 'panelRoute':
        return range
          ? t('firewall.domestic.reserved.panelRouteRange', { address, conflict })
          : t('firewall.domestic.reserved.panelRoute', { conflict });
      case 'netwatch':
        return range
          ? t('firewall.domestic.reserved.netwatchRange', { address, conflict })
          : t('firewall.domestic.reserved.netwatch', { conflict });
    }
  };

  const notifyError = (title: string, err: unknown) => {
    const conflict = domesticAddressConflict(err);
    toast.notify({
      title,
      description: conflict
        ? describeConflict(conflict)
        : err instanceof Error
          ? err.message
          : t('common.unknownError'),
      tone: 'danger',
    });
  };

  const onSubmit = async (request: UpdateDomesticAddressRequest) => {
    if (!creds) return;
    const target = editing;
    try {
      if (target) {
        await updateDomesticAddress(creds, target.id, request);
      } else {
        await addDomesticAddress(creds, request.address);
      }
    } catch (err) {
      notifyError(
        target
          ? t('firewall.domestic.toasts.updateFailed')
          : t('firewall.domestic.toasts.addFailed'),
        err,
      );
      throw err;
    }
    setAdding(false);
    setEditing(null);
    toast.notify({
      title: target
        ? t('firewall.domestic.toasts.updated', { address: request.address })
        : t('firewall.domestic.toasts.added', { address: request.address }),
      tone: 'success',
    });
    await reloadList();
  };

  const confirmDelete = async () => {
    if (!creds || !pendingDelete || deletingRef.current) return;
    const target = pendingDelete;
    deletingRef.current = true;
    setDeleting(true);
    try {
      await deleteDomesticAddress(creds, target.id);
    } catch (err) {
      notifyError(t('firewall.domestic.toasts.deleteFailed'), err);
      deletingRef.current = false;
      setDeleting(false);
      return;
    }
    deletingRef.current = false;
    setDeleting(false);
    setPendingDelete(null);
    toast.notify({
      title: t('firewall.domestic.toasts.deleted', { address: target.address }),
      tone: 'info',
    });
    await reloadList();
  };

  const columns: DataTableColumn<DomesticAddress>[] = [
    {
      key: 'address',
      header: t('firewall.domestic.columns.address'),
      render: (row) => (
        <span className="font-mono text-xs/normal" dir="ltr">
          {row.address}
        </span>
      ),
      sortValue: (row) => row.address,
    },
    {
      key: 'timeout',
      header: t('firewall.domestic.columns.timeout'),
      render: (row) =>
        row.timeout ? (
          <span className="font-mono text-xs/normal">{row.timeout}</span>
        ) : (
          <Badge>{t('firewall.domestic.never')}</Badge>
        ),
      sortValue: (row) => row.timeout,
    },
    {
      key: 'creationTime',
      header: t('firewall.domestic.columns.created'),
      render: (row) => (
        <span className="font-mono text-xs/normal" dir="ltr">
          {row.creationTime}
        </span>
      ),
    },
    {
      key: 'actions',
      header: '',
      sortable: false,
      width: '200px',
      render: (row) => (
        <Inline>
          <Button
            size="sm"
            variant="secondary"
            disabled={!creds}
            aria-label={t('firewall.domestic.editFor', { address: row.address })}
            onClick={() => setEditing(row)}
          >
            <Pencil size={14} aria-hidden /> {t('firewall.domestic.edit')}
          </Button>
          <Button
            size="sm"
            variant="danger"
            disabled={!creds}
            aria-label={t('firewall.domestic.deleteFor', { address: row.address })}
            onClick={() => setPendingDelete(row)}
          >
            <Trash2 size={14} aria-hidden /> {t('firewall.domestic.delete')}
          </Button>
        </Inline>
      ),
    },
  ];

  return (
    <Card data-testid="domestic-addresses">
      <CardHeader className="flex-row items-start justify-between gap-3 max-[768px]:flex-col max-[768px]:items-stretch [&>:first-child]:min-w-0">
        <div>
          <CardTitle>
            <Inline>
              <MapPin size={16} aria-hidden /> {t('firewall.domestic.title')}
              {country ? (
                <img
                  src={countryFlag(country)}
                  alt={countryName(country, language.code)}
                  title={countryName(country, language.code)}
                  // Iran's emblem sits in the middle, so its flag is cropped around the centre.
                  className={cn(
                    'h-3.5 w-5 rounded-[2px] object-cover object-left ring-1 ring-border',
                    country === 'IR' && 'object-center',
                  )}
                  data-testid="domestic-country-flag"
                />
              ) : null}
            </Inline>
          </CardTitle>
          <CardDescription>{t('firewall.domestic.description')}</CardDescription>
        </div>
        <div className="flex shrink-0 items-end gap-2 max-[768px]:shrink max-[768px]:flex-wrap max-[768px]:items-stretch">
          <Button size="sm" variant="success" onClick={() => setAdding(true)} disabled={!creds}>
            <Plus size={14} aria-hidden /> {t('firewall.domestic.add')}
          </Button>
          <Button
            size="sm"
            variant="secondary"
            onClick={onOpenSettings}
            aria-label={t('firewall.openSettings')}
            title={t('firewall.openSettings')}
          >
            <Settings size={16} aria-hidden />
          </Button>
        </div>
      </CardHeader>

      {error ? (
        <div className="rounded-sm bg-[rgba(239,68,68,0.08)] px-3 py-2 text-sm/normal text-destructive">
          {error}
        </div>
      ) : null}

      <DataTable
        columns={columns}
        rows={entries}
        rowKey={(row) => row.id}
        emptyMessage={loading ? t('firewall.domestic.loading') : t('firewall.domestic.empty')}
      />

      {adding || editing ? (
        <DomesticAddressDialog
          entry={editing}
          onCancel={() => {
            setAdding(false);
            setEditing(null);
          }}
          onSubmit={onSubmit}
        />
      ) : null}

      <ConfirmDialog
        open={!!pendingDelete}
        title={t('firewall.domestic.confirmDelete.title')}
        description={
          pendingDelete
            ? t('firewall.domestic.confirmDelete.description', { address: pendingDelete.address })
            : undefined
        }
        confirmLabel={deleting ? t('firewall.domestic.deleting') : t('firewall.domestic.delete')}
        destructive
        onConfirm={confirmDelete}
        onCancel={() => (deleting ? undefined : setPendingDelete(null))}
      />
    </Card>
  );
}
