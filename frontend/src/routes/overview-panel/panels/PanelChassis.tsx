import React, { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { PortSlot } from '../PortSlot';
import type { FormFactor, PanelProps } from '../types';
import { cx } from '../utils';

// The port diagram copies the device's physical rear panel, so it never mirrors.
const CHASSIS = 'inline-flex flex-col gap-3 [direction:ltr]';

const FRAMED =
  'min-w-full border border-border bg-[color-mix(in_srgb,var(--surface-alt)_60%,transparent)] px-6 py-4 shadow-[inset_0_1px_0_color-mix(in_srgb,#ffffff_6%,transparent)]';

const FORM_CLASS: Record<FormFactor, string> = {
  rackmount: 'rounded-md py-3',
  tower: 'rounded-xl',
  desktop: 'rounded-lg',
};

export const PanelChassis: React.FC<PanelProps> = ({ descriptor, slots, onSlotActivate, bare }) => {
  const { t } = useTranslation('overview');
  const rows = useMemo(() => {
    const byRow = new Map<number, typeof slots>();
    for (const slot of slots) {
      const list = byRow.get(slot.row) ?? [];
      list.push(slot);
      byRow.set(slot.row, list);
    }
    return [...byRow.entries()]
      .sort((a, b) => a[0] - b[0])
      .map(([, list]) => [...list].sort((a, b) => a.col - b.col));
  }, [slots]);

  return (
    <div className="min-w-0 max-w-full overflow-visible">
      <div
        className={cx(CHASSIS, !bare && FRAMED, !bare && FORM_CLASS[descriptor.form])}
        role="img"
        aria-label={t('ports.rearPanel', { model: descriptor.displayName })}
      >
        {rows.map((row, index) => (
          <div
            className="flex items-end gap-3 not-first:mt-2 max-[640px]:flex-wrap"
            key={row[0]?.id ?? `row-${index}`}
          >
            {row.map((slot) => (
              <PortSlot key={slot.id} slot={slot} onActivate={onSlotActivate} />
            ))}
          </div>
        ))}
      </div>
    </div>
  );
};
