import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge, Inline } from '@nasnet/ui';
import { fetchHealth } from '../api';
import { formatBuildVersion } from '../utils/format';
import { AppHeader } from './AppHeader';

const isDev = process.env.NODE_ENV !== 'production';

export const AppShell: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { t } = useTranslation('layout');
  const [version, setVersion] = useState('');

  useEffect(() => {
    const controller = new AbortController();
    fetchHealth(controller.signal)
      .then((health) => setVersion(formatBuildVersion(health.version)))
      .catch(() => {});
    return () => controller.abort();
  }, []);

  return (
    <div className="flex min-h-screen w-full flex-col bg-background">
      <AppHeader />
      <main className="flex w-full flex-1 flex-col">{children}</main>
      <footer className="flex w-full justify-center border-t border-border bg-surface px-6 py-4 text-xs/normal text-muted-foreground">
        <Inline $gap="8px" $justify="center">
          <span>
            {t('footer.copyright', { year: 2026, brand: t('brand.title') })}
            {version ? (
              <>
                {' '}
                <bdi>{version}</bdi>
              </>
            ) : null}
          </span>
          {isDev ? <Badge tone="warning">DEV</Badge> : null}
        </Inline>
      </footer>
    </div>
  );
};
