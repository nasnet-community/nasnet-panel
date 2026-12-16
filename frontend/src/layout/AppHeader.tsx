import { Link, useLocation } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { HeaderActions } from './HeaderActions';
import { activeRouterSectionId, routerSectionsWithPlugins } from './routerSections';
import { useSession } from '../state/SessionContext';
import { useRouter, useRouterStore } from '../state/RouterStoreContext';
import { useWizardGate } from '../state/WizardGateContext';
import { useInstalledPlugins } from '../state/InstalledPluginsContext';

export function AppHeader() {
  const { activeRouterId } = useSession();
  const { lastConnectedRouterId, selectedRouterId } = useRouterStore();
  const { statusFor } = useWizardGate();
  const { plugins } = useInstalledPlugins();
  const location = useLocation();
  const { t } = useTranslation('layout');
  const targetId = activeRouterId ?? lastConnectedRouterId ?? selectedRouterId ?? null;
  const router = useRouter(targetId ?? undefined);
  const logoTarget = targetId ? `/router/${targetId}` : '/';
  return (
    <header className="w-full border-b border-border bg-surface">
      <div className="mx-auto flex w-full max-w-[1280px] items-center justify-between gap-3 px-8 py-4 max-[640px]:px-4 max-[640px]:py-3">
        <Link
          to={logoTarget}
          className="inline-flex items-center gap-3 text-foreground! hover:no-underline!"
        >
          <img
            src="/favicon.png"
            alt={t('brand.logoAlt')}
            className="block size-11 rounded-full border border-border object-cover shadow-sm"
          />
          <div className="flex flex-col leading-[1.1]">
            <span className="text-lg/[1.1] font-semibold">{t('brand.title')}</span>
          </div>
        </Link>
        <div className="ms-auto flex items-center gap-3">
          <HeaderActions
            routerName={router?.name}
            routerId={targetId ?? undefined}
            sections={
              targetId && statusFor(targetId) === 'completed'
                ? routerSectionsWithPlugins(plugins)
                : undefined
            }
            activeSectionId={
              targetId ? activeRouterSectionId(location.pathname, targetId) : undefined
            }
          />
        </div>
      </div>
    </header>
  );
}
