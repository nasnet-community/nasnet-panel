import { useCallback, useEffect, useMemo, useState } from 'react';
import { TriangleAlert } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import {
  Button,
  Dialog,
  FieldStack,
  Input,
  Label,
  RadioGroup,
  Select,
  Stack,
  Switch,
  useToast,
} from '@nasnet/ui';
import {
  ApiError,
  changeDns,
  fetchDnsSuggestions,
  validateDnsChange,
  type DnsCredentials,
  type DnsForwarderListItem,
  type DnsForwarderType,
  type DnsSuggestion,
} from '../api';

const readonlyGridClass = 'grid grid-cols-[140px_1fr] items-center gap-3 text-sm';
const readonlyValueClass =
  'justify-self-start rounded-sm bg-surface-alt px-2.5 py-1 font-mono text-xs';

interface DNSChangeDialogProps {
  open: boolean;
  forwarder: DnsForwarderListItem;
  creds: DnsCredentials;
  onClose: () => void;
  onChanged: () => void;
}

// Forwarder names come from the API; only the displayed label is translated.
const FORWARDER_TYPES: readonly DnsForwarderType[] = [
  'VPN-Primary',
  'VPN-Backup1',
  'VPN-Backup2',
  'Foreign',
  'Domestic',
];

const IP_PLACEHOLDERS: Record<DnsForwarderType, string> = {
  'VPN-Primary': '9.9.9.9',
  'VPN-Backup1': '8.8.8.8',
  'VPN-Backup2': '8.8.4.4',
  Foreign: '149.112.112.112',
  Domestic: '217.218.127.127',
};

function isForwarderType(name: string): name is DnsForwarderType {
  return (FORWARDER_TYPES as readonly string[]).includes(name);
}

export function dnsTypeLabel(t: TFunction<'network'>, name: string): string {
  return isForwarderType(name) ? t(`dns.types.${name}`) : name;
}

function splitIps(ip: string): string[] {
  return ip
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean);
}

export function DNSChangeDialog({
  open,
  forwarder,
  creds,
  onClose,
  onChanged,
}: DNSChangeDialogProps) {
  const toast = useToast();
  const { t } = useTranslation('network');
  const currentIps = useMemo(() => splitIps(forwarder.ip), [forwarder.ip]);

  const [oldIp, setOldIp] = useState(() => currentIps[0] ?? '');
  const [newIp, setNewIp] = useState('');
  const [suggestions, setSuggestions] = useState<DnsSuggestion[]>([]);
  const [manualEntry, setManualEntry] = useState(false);
  const [busy, setBusy] = useState(false);
  const [warning, setWarning] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setOldIp(currentIps[0] ?? '');
    setNewIp('');
    setManualEntry(false);
    setWarning(null);
  }, [open, currentIps]);

  useEffect(() => {
    if (!open) return;
    const controller = new AbortController();
    fetchDnsSuggestions(creds, controller.signal)
      .then((data) => {
        const list = forwarder.name === 'Domestic' ? data.domestic : data.foreign;
        setSuggestions(list ?? []);
      })
      .catch(() => setSuggestions([]));
    return () => controller.abort();
  }, [open, creds, forwarder.name]);

  const suggestionOptions = useMemo(
    () =>
      suggestions.map((s) => ({
        value: s.ip,
        label: `${s.description} - ${s.ip}`,
      })),
    [suggestions],
  );

  const showManual = manualEntry || suggestionOptions.length === 0;

  const applyChange = useCallback(async () => {
    setBusy(true);
    try {
      await changeDns(creds, { oldIp, newIp: newIp.trim() });
      toast.notify({ title: t('dnsChange.changedTo', { ip: newIp.trim() }), tone: 'success' });
      onChanged();
      onClose();
    } catch (err) {
      const message = err instanceof Error ? err.message : t('dnsChange.changeFailedDetail');
      toast.notify({ title: t('dnsChange.changeFailed'), description: message, tone: 'danger' });
    } finally {
      setBusy(false);
    }
  }, [creds, oldIp, newIp, toast, onChanged, onClose, t]);

  const submit = async () => {
    const candidate = newIp.trim();
    if (!candidate) {
      toast.notify({ title: t('dnsChange.enterIp'), tone: 'warning' });
      return;
    }
    setBusy(true);
    setWarning(null);
    try {
      const result = await validateDnsChange(creds, oldIp, candidate);
      if (result.suitable) {
        setBusy(false);
        await applyChange();
        return;
      }
      setWarning(
        result.message || t('dnsChange.notSuitable', { ip: candidate, type: result.oldIpType }),
      );
    } catch (err) {
      if (err instanceof ApiError && err.status === 422) {
        setWarning(t('dnsChange.unverified', { message: err.message }));
      } else {
        const message = err instanceof Error ? err.message : t('dnsChange.verifyFailedDetail');
        toast.notify({ title: t('dnsChange.verifyFailed'), description: message, tone: 'danger' });
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={t('dnsChange.title')}
      size="md"
      footer={
        <>
          <Button variant="ghost" onClick={onClose} disabled={busy}>
            {t('common.cancel')}
          </Button>
          {warning ? (
            <Button variant="danger" onClick={applyChange} disabled={busy}>
              {busy ? t('common.changing') : t('dnsChange.continueAnyway')}
            </Button>
          ) : (
            <Button variant="primary" onClick={submit} disabled={busy}>
              {busy ? t('dnsChange.verifying') : t('common.change')}
            </Button>
          )}
        </>
      }
    >
      <Stack $gap="var(--space-md)">
        <div className={readonlyGridClass}>
          <span className="font-medium text-muted-foreground">{t('dnsChange.type')}</span>
          <span className={readonlyValueClass}>{dnsTypeLabel(t, forwarder.name)}</span>
        </div>

        {currentIps.length > 1 ? (
          <FieldStack>
            <Label as="span">{t('dnsChange.currentIpToReplace')}</Label>
            <RadioGroup
              name="dns-old-ip"
              value={oldIp}
              options={currentIps.map((ip) => ({ value: ip, label: ip }))}
              onChange={(value) => {
                setOldIp(value);
                setWarning(null);
              }}
              orientation="column"
              ariaLabel={t('dnsChange.currentIpToReplace')}
            />
          </FieldStack>
        ) : (
          <div className={readonlyGridClass}>
            <span className="font-medium text-muted-foreground">{t('dnsChange.currentIp')}</span>
            <span className={readonlyValueClass}>{oldIp}</span>
          </div>
        )}

        <FieldStack>
          <div className="flex items-center justify-between gap-3">
            <Label as="span" htmlFor={showManual ? 'dns-new-ip' : undefined} id="dns-new-ip-label">
              {t('dnsChange.newIp')}
            </Label>
            <Switch
              label={t('dnsChange.enterManually')}
              checked={showManual}
              onCheckedChange={(checked) => {
                setManualEntry(checked);
                setNewIp('');
                setWarning(null);
              }}
              disabled={busy || suggestionOptions.length === 0}
            />
          </div>
          {showManual ? (
            <Input
              id="dns-new-ip"
              value={newIp}
              onChange={(e) => {
                setNewIp(e.target.value);
                setWarning(null);
              }}
              placeholder={
                isForwarderType(forwarder.name)
                  ? IP_PLACEHOLDERS[forwarder.name]
                  : '149.112.112.112'
              }
              disabled={busy}
            />
          ) : (
            <Select
              options={suggestionOptions}
              value={suggestionOptions.some((o) => o.value === newIp.trim()) ? newIp.trim() : ''}
              onChange={(value) => {
                setNewIp(value);
                setWarning(null);
              }}
              placeholder={
                suggestionOptions.length > 0 ? t('dnsChange.select') : t('dnsChange.noSuggestions')
              }
              disabled={busy || suggestionOptions.length === 0}
              searchable
              searchPlaceholder={t('dnsChange.searchSuggestions')}
              aria-labelledby="dns-new-ip-label"
            />
          )}
          <p className="m-0 text-xs text-muted-foreground">
            {showManual ? t('dnsChange.hintManual') : t('dnsChange.hintSelect')}
          </p>
        </FieldStack>

        {warning ? (
          <div
            className="flex items-start gap-1 rounded-sm border border-warning bg-surface-alt p-2 text-sm"
            role="alert"
          >
            <TriangleAlert size={16} aria-hidden className="mt-0.5 shrink-0 text-warning" />
            <p>{warning}</p>
          </div>
        ) : null}
      </Stack>
    </Dialog>
  );
}
