import React, { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
  FieldRow,
  Inline,
  Input,
  Label,
  PasswordInput,
  Stack,
  Switch,
} from '@nasnet/ui';
import { modeLayout } from '../wizardClasses';
import type { InterfaceResponse, WifiInterfaceResponse } from '../../../api';
import type { Action, State } from '../state';
import { generatePassword, generateSsid } from './wifi/generate';
import { GenerateButton } from './wifi/GenerateButton';
import { WirelessPreview } from './wifi/WirelessPreview';
import { Collapsible } from './components/Collapsible';

interface Props {
  state: State;
  dispatch: React.Dispatch<Action>;
  interfaces: InterfaceResponse[];
  wifiInterfaces: WifiInterfaceResponse[];
  wifiSupported: boolean;
  footer?: React.ReactNode;
}

type BandKey = '24' | '5' | '6';

const BAND_LABELS: Record<BandKey, string> = {
  '24': '2.4 GHz',
  '5': '5 GHz',
  '6': '6 GHz',
};

const BAND_SUFFIXES: Record<BandKey, string> = {
  '24': '2.4G',
  '5': '5G',
  '6': '6G',
};

const WIRELESS_TYPES = ['wireless', 'wifi', 'wlan', 'w60g'];

interface WirelessEntry {
  name: string;
  label: string;
  suffix: string;
}

function bandKeyFor(wi: WifiInterfaceResponse): BandKey | null {
  const b = (wi.band ?? '').toLowerCase();
  if (b.startsWith('2')) return '24';
  if (b.startsWith('5')) return '5';
  if (b.startsWith('6')) return '6';
  const f = Number(wi.frequency);
  if (Number.isFinite(f)) {
    if (f >= 2400 && f < 2500) return '24';
    if (f >= 5000 && f < 5925) return '5';
    if (f >= 5925) return '6';
  }
  return null;
}

export function WifiStep({
  state,
  dispatch,
  interfaces,
  wifiInterfaces,
  wifiSupported,
  footer,
}: Props) {
  const { t } = useTranslation('easyConfig');
  const setText = (field: keyof State) => (e: React.ChangeEvent<HTMLInputElement>) =>
    dispatch({ type: 'setField', field, value: e.target.value });

  const wirelessEntries = useMemo<WirelessEntry[]>(() => {
    const fromList = interfaces
      .filter((i) => WIRELESS_TYPES.includes(i.type))
      .map((i) => {
        const wi = wifiInterfaces.find((w) => w.name === i.name || w.interface === i.name);
        const band = wi ? bandKeyFor(wi) : null;
        return {
          name: i.name,
          label: band ? BAND_LABELS[band] : i.name,
          suffix: band ? BAND_SUFFIXES[band] : i.name,
        };
      });
    if (fromList.length > 0) return fromList;
    return wifiInterfaces.map((wi) => {
      const band = bandKeyFor(wi);
      return {
        name: wi.name,
        label: band ? BAND_LABELS[band] : wi.name,
        suffix: band ? BAND_SUFFIXES[band] : wi.name,
      };
    });
  }, [interfaces, wifiInterfaces]);

  const multiBand = wirelessEntries.length > 1;
  const split = multiBand && state.wifiSplit;
  const labels = wirelessEntries.map((e) => e.label);
  const bandList = labels.join(t('wifi.bandSeparator'));

  const previewBands = split
    ? wirelessEntries.map((e) => ({
        id: e.name,
        ssid: state.ssid.trim() ? `${state.ssid}-${e.suffix}` : state.ssid,
        band: e.label,
      }))
    : [{ ssid: state.ssid, band: labels.length > 1 ? bandList : labels[0] }];

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('wifi.title')}</CardTitle>
        <CardDescription>
          {wifiSupported ? t('wifi.description') : t('wifi.noHardware')}
        </CardDescription>
      </CardHeader>
      <div className={modeLayout}>
        <Stack>
          <Inline>
            <Switch
              label={
                wifiSupported
                  ? state.wifiEnabled
                    ? t('wifi.enabled')
                    : t('wifi.disabled')
                  : t('wifi.notAvailable')
              }
              checked={state.wifiEnabled}
              disabled={!wifiSupported}
              onCheckedChange={(checked) =>
                dispatch({ type: 'setField', field: 'wifiEnabled', value: checked })
              }
            />
          </Inline>
          <Collapsible open={state.wifiEnabled}>
            <Stack>
              <FieldRow>
                <Label>
                  <span>{t('wifi.ssid')}</span>
                  <div className="flex gap-1">
                    <Input
                      value={state.ssid}
                      onChange={setText('ssid')}
                      aria-label={t('wifi.ssid')}
                      className="min-w-0 flex-1"
                    />
                    <GenerateButton
                      ariaLabel={t('wifi.generateSsid')}
                      onClick={() =>
                        dispatch({ type: 'setField', field: 'ssid', value: generateSsid() })
                      }
                    />
                  </div>
                </Label>
              </FieldRow>
              <FieldRow>
                <Label>
                  <span>{t('wifi.password')}</span>
                  <div className="flex gap-1">
                    {/* The field's own wrapper takes the free width, like the SSID input. */}
                    <div className="min-w-0 flex-1">
                      <PasswordInput
                        value={state.wifiPassword}
                        onChange={setText('wifiPassword')}
                        aria-label={t('wifi.passwordAria')}
                      />
                    </div>
                    <GenerateButton
                      ariaLabel={t('wifi.generatePassword')}
                      onClick={() =>
                        dispatch({
                          type: 'setField',
                          field: 'wifiPassword',
                          value: generatePassword(),
                        })
                      }
                    />
                  </div>
                </Label>
              </FieldRow>
              {multiBand ? (
                <Inline>
                  <Switch
                    label={t('wifi.split', { bands: bandList })}
                    checked={state.wifiSplit}
                    onCheckedChange={(checked) =>
                      dispatch({ type: 'setField', field: 'wifiSplit', value: checked })
                    }
                  />
                </Inline>
              ) : null}
            </Stack>
          </Collapsible>
        </Stack>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
          <WirelessPreview bands={previewBands} enabled={state.wifiEnabled} />
        </div>
      </div>
      {footer}
    </Card>
  );
}
