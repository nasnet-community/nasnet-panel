import { CheckCircle2, XCircle } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { cn } from '@nasnet-community/ui';

const OPTION =
  'inline-flex cursor-pointer items-center gap-1.5 rounded-pill border-0 bg-transparent px-3.5 py-1.5 text-sm/normal font-medium text-muted-foreground transition-[background,color] duration-120 ease-[ease-out] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-success';
const ACTIVE = 'bg-surface shadow-[0_1px_2px_rgba(0,0,0,0.06)]';

interface Props {
  value: boolean;
  onChange: (next: boolean) => void;
}

export function EnabledToggle({ value, onChange }: Props) {
  const { t } = useTranslation('easyConfig');
  return (
    <div
      className="inline-flex gap-1 rounded-pill border border-border bg-surface-alt p-1"
      role="group"
      aria-label={t('wifi.toggleAria')}
    >
      <button
        type="button"
        className={cn(OPTION, value ? 'hover:text-foreground' : [ACTIVE, 'text-destructive'])}
        onClick={() => onChange(false)}
        aria-pressed={!value}
      >
        <XCircle size={14} strokeWidth={2} /> {t('wifi.toggleDisabled')}
      </button>
      <button
        type="button"
        className={cn(OPTION, value ? [ACTIVE, 'text-success'] : 'hover:text-foreground')}
        onClick={() => onChange(true)}
        aria-pressed={value}
      >
        <CheckCircle2 size={14} strokeWidth={2} /> {t('wifi.toggleEnabled')}
      </button>
    </div>
  );
}
