import React, { useCallback, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import type { InterfaceResponse } from '../../api';
import { PANEL_REGISTRY } from './panels';
import { POWER_ACTION, type PowerAction, mapPorts } from './mapPorts';
import { resolveModelStrict } from './resolveModel';
import type { IfaceLink, ResolvedSlot } from './types';

export interface RouterPortDiagramCardProps {
  model: string;
  interfaces: InterfaceResponse[];
  onPower?: (action: PowerAction) => void;
  onPortSelect?: (ifaceName: string) => void;
  showPowerControls?: boolean;
  ifaceRates?: Readonly<Record<string, IfaceLink>>;
}

export const RouterPortDiagramCard: React.FC<RouterPortDiagramCardProps> = React.memo(
  function RouterPortDiagramCardInner({
    model,
    interfaces,
    onPower,
    onPortSelect,
    showPowerControls = true,
    ifaceRates,
  }) {
    // mapPorts builds translated tooltips; t changes with the language, so the memo reruns.
    const { t } = useTranslation('overview');
    const { descriptor, slots } = useMemo(() => {
      const resolved = resolveModelStrict(model);
      const baseSlots = showPowerControls
        ? resolved.slots
        : resolved.slots.filter((s) => s.kind !== 'power' && s.kind !== 'reset');
      return { descriptor: resolved, slots: mapPorts(baseSlots, interfaces, ifaceRates, t) };
    }, [model, interfaces, showPowerControls, ifaceRates, t]);

    const Panel = PANEL_REGISTRY[descriptor.key];

    const handleSlot = useCallback(
      (slot: ResolvedSlot) => {
        const action = POWER_ACTION[slot.kind];
        if (action) {
          onPower?.(action);
          return;
        }
        if (slot.ifaceName) onPortSelect?.(slot.ifaceName);
      },
      [onPower, onPortSelect],
    );

    return (
      <div
        className="flex min-w-0 max-w-full justify-end pt-4 max-[640px]:justify-start [&>div]:ms-auto [&>div]:min-w-0 [&>div]:max-w-full max-[640px]:[&>div]:ms-0"
        data-testid="port-diagram"
      >
        <span className="sr-only" data-testid="panel-model">
          {descriptor.displayName}
        </span>
        <Panel descriptor={descriptor} slots={slots} onSlotActivate={handleSlot} bare />
      </div>
    );
  },
);
