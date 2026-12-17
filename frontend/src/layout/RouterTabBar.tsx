import { useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Tabs } from '@nasnet/ui';
import { useSession } from '../state/SessionContext';
import { useRouterStore } from '../state/RouterStoreContext';
import { useInstalledPlugins } from '../state/InstalledPluginsContext';
import { routerSectionsWithPlugins } from './routerSections';

export function RouterTabBar({
  routerId,
  activeId,
}: {
  routerId?: string | null;
  activeId?: string;
}) {
  const navigate = useNavigate();
  const { t } = useTranslation('layout');
  const { activeRouterId } = useSession();
  const { routers, lastConnectedRouterId, selectedRouterId } = useRouterStore();
  const { plugins } = useInstalledPlugins();
  const sections = routerSectionsWithPlugins(plugins);
  const targetId =
    routerId ??
    activeRouterId ??
    lastConnectedRouterId ??
    selectedRouterId ??
    routers[0]?.id ??
    null;

  if (!targetId) return null;

  return (
    <div className="w-full border-b border-border bg-surface max-[768px]:hidden">
      <div className="mx-auto w-full max-w-[1280px] px-8">
        <Tabs
          items={sections}
          activeId={activeId ?? ''}
          onChange={(tabId) => {
            const item = sections.find((s) => s.id === tabId);
            if (!item) return;
            navigate(`/router/${targetId}${item.path ? `/${item.path}` : ''}`);
          }}
          ariaLabel={t('sections.ariaLabel')}
        />
      </div>
    </div>
  );
}
