import { Trash2, Wifi } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Badge, Button, Inline, Switch } from '@nasnet/ui';
import type { Interface, WirelessSettings } from '../../api';
import { cn } from '@nasnet-community/ui';
import { ICON_TONE, toneClass } from './utils';

interface Props {
  iface: Interface;
  settings: WirelessSettings;
  onToggle: (running: boolean) => void;
  onEdit: (iface: Interface) => void;
  onDelete: (iface: Interface) => void;
}

// RouterOS mode names (AP, Station Bridge…) are shown as-is in every language.
const formatMode = (mode: string): string =>
  mode
    .split('-')
    .map((part) =>
      part.toLowerCase() === 'ap' ? 'AP' : part.charAt(0).toUpperCase() + part.slice(1),
    )
    .join(' ');

const isStationMode = (mode: string): boolean => mode.toLowerCase().startsWith('station');

export function InterfaceRow({ iface, settings, onToggle, onEdit, onDelete }: Props) {
  const { t } = useTranslation('wireless');
  const enabled = !iface.disabled;
  const station = iface.mode ? isStationMode(iface.mode) : false;
  // A radio with nothing configured has no SSID of its own and none to inherit.
  const ssid = iface.ssid || settings.ssid;
  return (
    <div className="grid grid-cols-[auto_1fr_auto] items-center gap-4 rounded-md border border-border p-3">
      <div className={cn(ICON_TONE, toneClass('primary'))}>
        <Wifi size={14} />
      </div>
      <div>
        {ssid ? (
          <strong dir="auto">{ssid}</strong>
        ) : (
          <strong className="font-normal text-muted-foreground italic">
            {t('interfaces.noSsid')}
          </strong>
        )}{' '}
        <span className="text-sm/normal text-muted-foreground">
          (<bdi>{iface.name}</bdi>)
        </span>
        {iface.mode ? (
          <>
            {' '}
            <Badge
              className={
                station
                  ? 'bg-primary-hover text-primary-foreground'
                  : 'border border-border bg-transparent text-muted-foreground'
              }
            >
              {formatMode(iface.mode)}
            </Badge>
          </>
        ) : null}
        {iface.isVirtual ? (
          <>
            {' '}
            <Badge tone="neutral">{t('interfaces.virtual')}</Badge>
          </>
        ) : null}
        <div>
          {enabled ? (
            iface.running ? (
              <Badge tone="success">{t('interfaces.active')}</Badge>
            ) : (
              <Badge tone="primary">{t('interfaces.idle')}</Badge>
            )
          ) : null}{' '}
          {(iface.securityTypes && iface.securityTypes.length > 0
            ? iface.securityTypes
            : settings.securityTypes
          ).map((s) => (
            <Badge key={s} tone="neutral">
              {s}
            </Badge>
          ))}{' '}
          <Badge tone="neutral">{(iface.band ?? settings.band).toUpperCase()}</Badge>{' '}
          {settings.countryCode ? <Badge tone="neutral">{settings.countryCode}</Badge> : null}
        </div>
      </div>
      <Inline $gap="12px">
        <Switch
          aria-label={t('interfaces.enableAria', { name: iface.name })}
          checked={enabled}
          onCheckedChange={(checked) => onToggle(checked)}
        />
        <Button size="sm" variant="secondary" onClick={() => onEdit(iface)}>
          {t('interfaces.edit')}
        </Button>
        {iface.isVirtual ? (
          <Button
            size="sm"
            variant="danger"
            onClick={() => onDelete(iface)}
            aria-label={t('interfaces.deleteAria', { name: iface.name })}
            title={t('interfaces.delete')}
          >
            <Trash2 size={14} aria-hidden />
          </Button>
        ) : null}
      </Inline>
    </div>
  );
}
