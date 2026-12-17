import React from 'react';
import { Laptop, SatelliteDish, Server, Wifi } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import {
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
  DualLinkFlow,
  FlowDiagram,
  RadioGroup,
} from '@nasnet/ui';
import { cn } from '@nasnet-community/ui';
import { flowItem, flowStage, modeLayout } from '../wizardClasses';
import type { Action, Mode, State } from '../state';

const modeOptions = (t: TFunction<'easyConfig'>) => [
  {
    value: 'dual-link',
    label: t('mode.dualLink.label'),
    description: t('mode.dualLink.description'),
  },
  {
    value: 'starlink-only',
    label: t('mode.starlinkOnly.label'),
    description: t('mode.starlinkOnly.description'),
  },
];

const starlinkFlowNodes = (t: TFunction<'easyConfig'>) => [
  { id: 'user', icon: <Laptop size={32} strokeWidth={1.75} />, label: t('flow.user') },
  { id: 'router', icon: <Wifi size={32} strokeWidth={1.75} />, label: t('flow.router') },
  { id: 'wan', icon: <SatelliteDish size={32} strokeWidth={1.75} />, label: t('flow.starlink') },
  { id: 'site', icon: <Server size={32} strokeWidth={1.75} />, label: t('flow.foreignSite') },
];

interface Props {
  state: State;
  dispatch: React.Dispatch<Action>;
  footer?: React.ReactNode;
}

export function ModeStep({ state, dispatch, footer }: Props) {
  const { t } = useTranslation('easyConfig');
  const [preview, setPreview] = React.useState<Mode | null>(null);
  const activeMode: Mode = preview ?? state.mode ?? 'starlink-only';
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('mode.title')}</CardTitle>
        <CardDescription>{t('mode.description')}</CardDescription>
      </CardHeader>
      <div className={modeLayout}>
        <div className="flex flex-col gap-3">
          <RadioGroup
            name="easy-config-mode"
            ariaLabel={t('mode.ariaLabel')}
            value={state.mode ?? ''}
            orientation="column"
            options={modeOptions(t)}
            onChange={(v) => dispatch({ type: 'setMode', mode: v as Mode })}
            onOptionHover={(v) => setPreview(v as Mode | null)}
          />
          {footer}
        </div>
        <div className={flowStage}>
          <div
            className={cn(
              'size-full transition-transform duration-[520ms] ease-[cubic-bezier(0.2,0.8,0.2,1)] will-change-transform motion-reduce:transition-none',
              preview && '[transform:scale(1.15)]',
            )}
          >
            <div key={activeMode} className={flowItem}>
              {activeMode === 'dual-link' ? (
                <DualLinkFlow />
              ) : (
                <FlowDiagram ariaLabel={t('flow.starlinkOnlyAria')} nodes={starlinkFlowNodes(t)} />
              )}
            </div>
          </div>
        </div>
      </div>
    </Card>
  );
}
