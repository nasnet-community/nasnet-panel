import React from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@nasnet-community/ui';

export interface VpnTypeTile<V extends string> {
  value: V;
  label: string;
  icon: React.ReactNode;
  disabled?: boolean;
}

interface Props<V extends string> {
  ariaLabel: string;
  legend: string;
  value: V;
  tiles: Array<VpnTypeTile<V>>;
  onChange: (next: V) => void;
}

export function VpnTypeTilePicker<V extends string>({
  ariaLabel,
  legend,
  value,
  tiles,
  onChange,
}: Props<V>) {
  const { t } = useTranslation('vpn');
  return (
    <div className="flex flex-col gap-2">
      <span className="text-xs/normal font-medium tracking-[0.06em] text-muted-foreground uppercase">
        {legend}
      </span>
      <div className="grid grid-cols-4 gap-3" role="radiogroup" aria-label={ariaLabel}>
        {tiles.map((tile) => {
          const active = tile.value === value;
          return (
            <button
              type="button"
              key={tile.value}
              role="radio"
              aria-checked={active}
              aria-label={tile.label}
              disabled={tile.disabled}
              onClick={() => onChange(tile.value)}
              className={cn(
                'relative flex aspect-square cursor-pointer flex-col items-center justify-center gap-1.5 rounded-md border border-border bg-surface p-2 text-foreground transition-[border-color,color] duration-(--dur-fast) ease-out hover:enabled:border-border-strong focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-success disabled:cursor-not-allowed disabled:opacity-50',
                active && 'border-success shadow-[inset_0_0_0_1px_var(--success)]',
              )}
            >
              <span
                className={cn(
                  'inline-flex size-8 items-center justify-center',
                  active && 'text-success',
                )}
              >
                {tile.icon}
              </span>
              <span className="text-center text-sm/normal font-medium">{tile.label}</span>
              {tile.disabled ? (
                <span className="text-xs/normal tracking-[0.04em] text-muted-foreground uppercase">
                  {t('typePicker.soon')}
                </span>
              ) : null}
            </button>
          );
        })}
      </div>
    </div>
  );
}
