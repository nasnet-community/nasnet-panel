import React from 'react';
import { EthernetPort, Radio, Smartphone, Wifi } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { InterfaceType } from '../../state';
import { cn } from '@nasnet-community/ui';

interface TileConfig {
  type: InterfaceType;
  icon: React.ReactNode;
}

// Labels come from `wan.types.<type>` at render.
const TILES: TileConfig[] = [
  { type: 'ethernet', icon: <EthernetPort size={22} strokeWidth={1.75} /> },
  { type: 'wireless', icon: <Wifi size={22} strokeWidth={1.75} /> },
  { type: 'sfp', icon: <Radio size={22} strokeWidth={1.75} /> },
  { type: 'lte', icon: <Smartphone size={22} strokeWidth={1.75} /> },
];

interface Props {
  value: InterfaceType;
  availableTypes?: InterfaceType[];
  onChange: (next: InterfaceType) => void;
}

export function InterfaceTypePicker({ value, availableTypes, onChange }: Props) {
  const { t } = useTranslation('easyConfig');
  const visible = availableTypes
    ? TILES.filter((tile) => availableTypes.includes(tile.type))
    : TILES;

  if (visible.length === 0) return null;

  return (
    <div className="grid grid-cols-4 gap-3" role="radiogroup" aria-label={t('wan.interfaceType')}>
      {visible.map((tile) => {
        const active = value === tile.type;
        const label = t(`wan.types.${tile.type}`);
        return (
          <button
            type="button"
            key={tile.type}
            role="radio"
            aria-checked={active}
            aria-label={label}
            onClick={() => onChange(tile.type)}
            className={cn(
              'group relative flex cursor-pointer flex-col items-center justify-center gap-1 rounded-md border border-border bg-surface p-2 text-foreground transition-[border-color,color] duration-120 ease-[ease-out] not-disabled:hover:border-border-strong focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-success disabled:cursor-not-allowed disabled:opacity-55',
              active && 'border-success',
            )}
          >
            <span className="inline-flex size-8 items-center justify-center rounded-sm bg-transparent group-aria-checked:text-success">
              {tile.icon}
            </span>
            <span className="text-sm/normal font-medium">{label}</span>
          </button>
        );
      })}
    </div>
  );
}
