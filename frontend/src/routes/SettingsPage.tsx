import { useMemo, useRef, type KeyboardEvent } from 'react';
import { useParams, useSearchParams } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { cn } from '@nasnet-community/ui';
import { DomesticBlockCard } from './settings/DomesticBlockCard';
import { DomesticListUpdateCard } from './settings/DomesticListUpdateCard';
import { PortScanCard } from './settings/PortScanCard';
import { ServicesCard } from './settings/ServicesCard';
import { useSession } from '../state/SessionContext';
import { useRouter } from '../state/RouterStoreContext';
import type { SystemCredentials } from '../api';

const tabClass =
  'flex w-full cursor-pointer appearance-none items-center gap-2 rounded-sm border-none bg-transparent px-3 py-2.5 text-start text-sm font-medium text-muted-foreground transition-colors duration-[120ms] hover:bg-surface-alt hover:text-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary max-[768px]:w-auto max-[768px]:whitespace-nowrap [&_svg]:shrink-0';
const tabActiveClass = 'bg-surface-alt font-semibold text-foreground';

type SectionId = 'domestic' | 'services' | 'security';

interface Section {
  id: SectionId;
  label: string;
}

export function SettingsPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter(id);
  const { getCredentials } = useSession();
  const { t } = useTranslation('tools');
  const [params, setParams] = useSearchParams();
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);

  const creds = useMemo<SystemCredentials | null>(() => {
    if (!id) return null;
    const c = getCredentials(id);
    const host = router?.host;
    if (!c || !host) return null;
    return { host, username: c.username, password: c.password };
  }, [id, router?.host, getCredentials]);

  const sections: Section[] = [
    { id: 'domestic', label: t('settings.tabs.domestic') },
    { id: 'services', label: t('settings.tabs.services') },
    { id: 'security', label: t('settings.tabs.security') },
  ];
  const active = sections.find((s) => s.id === params.get('tab')) ?? sections[0];

  const select = (section: Section) =>
    setParams((prev) => {
      const next = new URLSearchParams(prev);
      next.set('tab', section.id);
      return next;
    });

  // Arrow keys move between tabs; the list is vertical on desktop and horizontal on phones.
  const onKeyDown = (e: KeyboardEvent<HTMLButtonElement>, index: number) => {
    const step = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 }[e.key];
    let target: number | null = null;
    if (step !== undefined) target = (index + step + sections.length) % sections.length;
    if (e.key === 'Home') target = 0;
    if (e.key === 'End') target = sections.length - 1;
    if (target === null) return;
    e.preventDefault();
    select(sections[target]);
    tabRefs.current[target]?.focus();
  };

  return (
    <div className="grid grid-cols-[220px_minmax(0,1fr)] items-start gap-4 max-[768px]:grid-cols-[minmax(0,1fr)]">
      <div
        className="flex flex-col gap-0.5 rounded-md border border-border bg-surface p-2 max-[768px]:flex-row max-[768px]:overflow-x-auto"
        role="tablist"
        aria-orientation="vertical"
        aria-label={t('settings.tabs.label')}
      >
        {sections.map((section, index) => {
          const selected = section.id === active.id;
          return (
            <button
              key={section.id}
              ref={(el) => {
                tabRefs.current[index] = el;
              }}
              type="button"
              role="tab"
              id={`settings-tab-${section.id}`}
              aria-selected={selected}
              aria-controls={`settings-panel-${section.id}`}
              tabIndex={selected ? 0 : -1}
              className={cn(tabClass, selected && tabActiveClass)}
              onClick={() => select(section)}
              onKeyDown={(e) => onKeyDown(e, index)}
            >
              {section.label}
            </button>
          );
        })}
      </div>
      <div
        className="min-w-0"
        role="tabpanel"
        id={`settings-panel-${active.id}`}
        aria-labelledby={`settings-tab-${active.id}`}
      >
        {active.id === 'domestic' ? <DomesticListUpdateCard key={id} creds={creds} /> : null}
        {active.id === 'services' ? <ServicesCard key={id} creds={creds} /> : null}
        {active.id === 'security' ? (
          <div key={id} className="flex flex-col gap-4">
            <PortScanCard creds={creds} />
            <DomesticBlockCard creds={creds} />
          </div>
        ) : null}
      </div>
    </div>
  );
}
