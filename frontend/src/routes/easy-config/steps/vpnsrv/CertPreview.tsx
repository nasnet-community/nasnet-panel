import { ShieldCheck } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { cn } from '@nasnet-community/ui';

interface Props {
  username: string;
}

const VARIANTS: Array<{ proto: 'TCP'; suffix: string }> = [{ proto: 'TCP', suffix: 'ovpn-tcp' }];

export function CertPreview({ username }: Props) {
  const { t } = useTranslation('easyConfig');
  const name = username.trim() || t('vpnServer.certPlaceholder');
  const isPlaceholder = !username.trim();
  return (
    <div
      className="flex size-full min-h-[240px] flex-row flex-wrap items-center justify-center gap-6 p-4"
      aria-live="polite"
    >
      {VARIANTS.map((v) => (
        <div key={v.suffix} className="flex flex-col items-center gap-2">
          <div
            className={cn(
              'inline-flex size-[72px] items-center justify-center text-success transition-colors duration-240 ease-[ease]',
              isPlaceholder && 'text-muted-foreground',
            )}
          >
            <ShieldCheck size={48} strokeWidth={1.75} />
          </div>
          <div
            className={cn(
              'text-center text-base/normal font-semibold tracking-[0.01em] break-all text-foreground',
              isPlaceholder && 'text-muted-foreground italic',
            )}
          >
            {name}-{v.suffix}
          </div>
          <p className="m-0 text-xs/normal font-medium tracking-[0.08em] text-muted-foreground uppercase">
            {v.proto}
          </p>
        </div>
      ))}
    </div>
  );
}
