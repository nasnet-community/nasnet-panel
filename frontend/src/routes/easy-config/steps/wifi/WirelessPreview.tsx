import { Wifi, WifiOff } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { cn } from '@nasnet-community/ui';

export interface WirelessPreviewBand {
  id?: string;
  ssid: string;
  band?: string;
}

interface Props {
  bands: WirelessPreviewBand[];
  enabled: boolean;
}

export function WirelessPreview({ bands, enabled }: Props) {
  const { t } = useTranslation('easyConfig');
  return (
    <div
      className="flex size-full min-h-[240px] flex-col items-center justify-center gap-3 p-4"
      aria-live="polite"
    >
      <div
        className={cn(
          'flex w-full flex-col items-center justify-center gap-4',
          bands.length > 1 && 'flex-row flex-wrap gap-6',
        )}
      >
        {bands.map((b) => {
          const ssid = b.ssid.trim() || t('wifi.previewPlaceholder');
          const isPlaceholder = !b.ssid.trim();
          const key = b.id ?? b.band ?? 'single';
          return (
            <div
              key={key}
              className="flex min-w-0 flex-[1_1_0] flex-col items-center justify-center gap-2"
            >
              <div
                className={cn(
                  'inline-flex size-24 items-center justify-center text-success transition-colors duration-240 ease-[ease]',
                  !enabled && 'text-muted-foreground',
                )}
              >
                {enabled ? (
                  <Wifi size={56} strokeWidth={1.75} />
                ) : (
                  <WifiOff size={56} strokeWidth={1.75} />
                )}
              </div>
              <div
                className={cn(
                  'text-center text-lg/normal font-semibold tracking-[0.01em] [word-break:break-word] text-foreground',
                  isPlaceholder && 'font-normal text-muted-foreground italic',
                )}
              >
                {ssid}
              </div>
              {b.band ? (
                <p className="m-0 text-xs/normal font-medium tracking-[0.08em] text-muted-foreground uppercase">
                  {b.band}
                </p>
              ) : null}
            </div>
          );
        })}
      </div>
      {/* <p className="m-0 text-center text-sm/normal text-muted-foreground">
        {enabled ? 'Broadcasted from your router' : 'Wireless network is disabled'}
      </p> */}
    </div>
  );
}
