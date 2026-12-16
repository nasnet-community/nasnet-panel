import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { BellOff, CheckCheck } from 'lucide-react';
import {
  Badge,
  Button,
  Card,
  EmptyState,
  PageActions,
  PageHeader,
  PageShell,
  PageSubtitle,
  PageTitle,
  Skeleton,
  useToast,
} from '@nasnet/ui';
import { RouterTabBar } from '../layout/RouterTabBar';
import { useNotifications } from '../state/NotificationsContext';
import { cn } from '@nasnet-community/ui';
import { useFormat } from '../utils/useFormat';

export function NotificationsPage() {
  const { notifications, unreadCount, available, markRead, markAllRead } = useNotifications();
  const { t } = useTranslation('tools');
  const format = useFormat();
  const toast = useToast();
  const [markingAll, setMarkingAll] = useState(false);

  const loading = available && notifications === null;
  const rows = notifications ?? [];

  const markOne = async (id: string) => {
    if (!(await markRead(id)))
      toast.notify({ title: t('notifications.markFailed'), tone: 'danger' });
  };

  const markEverything = async () => {
    setMarkingAll(true);
    const ok = await markAllRead();
    setMarkingAll(false);
    if (!ok) toast.notify({ title: t('notifications.markFailed'), tone: 'danger' });
  };

  return (
    <>
      <RouterTabBar />
      <PageShell>
        <PageHeader>
          <div>
            <PageTitle>{t('notifications.title')}</PageTitle>
            <PageSubtitle>{t('notifications.subtitle')}</PageSubtitle>
          </div>
          <PageActions>
            <Button
              variant="secondary"
              onClick={() => {
                void markEverything();
              }}
              disabled={unreadCount === 0 || markingAll}
              loading={markingAll}
            >
              <CheckCheck size={16} aria-hidden /> {t('notifications.markAllRead')}
            </Button>
          </PageActions>
        </PageHeader>

        <Card data-testid="notifications-card">
          {loading ? (
            <div className="flex flex-col gap-4" aria-busy aria-label={t('notifications.loading')}>
              {Array.from({ length: 4 }, (_, i) => (
                <div key={i} className="flex flex-col gap-2">
                  <Skeleton width="40%" height={14} />
                  <Skeleton height={12} />
                </div>
              ))}
            </div>
          ) : rows.length === 0 ? (
            <EmptyState
              icon={<BellOff size={28} aria-hidden className="text-muted-foreground opacity-70" />}
              title={t('notifications.empty')}
              description={t('notifications.emptyDescription')}
            />
          ) : (
            <ul className="m-0 flex list-none flex-col p-0">
              {rows.map((n) => (
                <li
                  key={n.id}
                  className="flex items-start justify-between gap-3 border-b border-border py-3 first:pt-0 last:border-b-0 last:pb-0 max-[640px]:flex-col max-[640px]:gap-2"
                  data-testid="notification-row"
                >
                  <div className="flex min-w-0 flex-col gap-1">
                    <span
                      className={cn(
                        'block wrap-anywhere text-foreground *:align-middle',
                        n.read ? 'font-medium' : 'font-semibold',
                      )}
                    >
                      {!n.read ? (
                        <span
                          className="me-2 inline-block size-2 rounded-full bg-success"
                          aria-hidden
                        />
                      ) : null}
                      <span dir="auto">{n.title}</span>
                      {!n.read ? (
                        <Badge tone="success" className="ms-2">
                          {t('notifications.new')}
                        </Badge>
                      ) : null}
                    </span>
                    {n.message ? (
                      <p
                        className="m-0 text-sm/normal wrap-anywhere whitespace-pre-line text-muted-foreground"
                        dir="auto"
                      >
                        {n.message}
                      </p>
                    ) : null}
                    {Number.isNaN(Date.parse(n.createdAt)) ? null : (
                      <time className="text-xs/normal text-muted-foreground" dateTime={n.createdAt}>
                        {format.dateTime(n.createdAt, { dateStyle: 'medium', timeStyle: 'short' })}
                      </time>
                    )}
                  </div>
                  {!n.read ? (
                    <Button
                      size="sm"
                      variant="secondary"
                      className="shrink-0 whitespace-nowrap"
                      onClick={() => {
                        void markOne(n.id);
                      }}
                    >
                      {t('notifications.markRead')}
                    </Button>
                  ) : null}
                </li>
              ))}
            </ul>
          )}
        </Card>
      </PageShell>
    </>
  );
}
