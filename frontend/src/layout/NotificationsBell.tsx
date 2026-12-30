import { useEffect, useRef, useState, type CSSProperties } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Bell, BellOff } from 'lucide-react';
import { Skeleton } from '@nasnet/ui';
import { useNotifications } from '../state/NotificationsContext';
import { useFormat } from '../utils/useFormat';
import { useNotificationText } from '../utils/useNotificationText';
import { cn } from '@nasnet-community/ui';

const PREVIEW_COUNT = 5;

export function NotificationsBell() {
  const { notifications, unreadCount, available, markRead } = useNotifications();
  const { t } = useTranslation('tools');
  const format = useFormat();
  const textOf = useNotificationText();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const [panelTop, setPanelTop] = useState(0);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!open) return;
    const handlePointer = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    document.addEventListener('pointerdown', handlePointer);
    document.addEventListener('keydown', handleKey);
    return () => {
      document.removeEventListener('pointerdown', handlePointer);
      document.removeEventListener('keydown', handleKey);
    };
  }, [open]);

  if (!available) return null;

  const toggle = () => {
    // On phones the panel spans the screen below the header instead of hanging off the bell.
    setPanelTop((triggerRef.current?.getBoundingClientRect().bottom ?? 0) + 6);
    setOpen((v) => !v);
  };

  const preview = notifications?.slice(0, PREVIEW_COUNT).map((n) => ({ ...n, ...textOf(n) }));
  const badge = unreadCount > 9 ? `${format.number(9)}+` : format.number(unreadCount);

  return (
    <div className="relative inline-flex" ref={rootRef}>
      <button
        ref={triggerRef}
        type="button"
        className="relative inline-flex size-9 cursor-pointer appearance-none items-center justify-center rounded-md border-0 bg-transparent text-foreground transition-colors duration-120 ease-out hover:bg-surface-alt focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary aria-expanded:bg-surface-alt max-[768px]:size-10"
        aria-haspopup="true"
        aria-expanded={open}
        aria-label={
          unreadCount > 0
            ? t('notifications.bellUnread', { count: format.number(unreadCount) })
            : t('notifications.bell')
        }
        title={t('notifications.bell')}
        onClick={toggle}
      >
        <Bell size={18} aria-hidden />
        {unreadCount > 0 ? (
          <span
            className="pointer-events-none absolute -end-1 top-0 h-[18px] min-w-[18px] rounded-pill border-2 border-surface bg-destructive px-[5px] text-center text-xs/[14px] font-semibold text-white"
            aria-hidden
            data-testid="notifications-unread-count"
          >
            {badge}
          </span>
        ) : null}
      </button>
      {open ? (
        <div
          className="absolute end-0 top-[calc(100%+6px)] z-20 flex w-[340px] flex-col overflow-hidden rounded-md border border-border bg-surface shadow-md max-[768px]:fixed max-[768px]:inset-x-3 max-[768px]:top-(--panel-top) max-[768px]:w-auto"
          style={{ '--panel-top': `${panelTop}px` } as CSSProperties}
          data-testid="notifications-panel"
        >
          <div className="flex items-baseline justify-between gap-2 border-b border-border px-3 py-2">
            <span className="text-sm/normal font-semibold text-foreground">
              {t('notifications.title')}
            </span>
            {unreadCount > 0 ? (
              <span className="text-xs/normal text-muted-foreground">
                {t('notifications.unread', { count: format.number(unreadCount) })}
              </span>
            ) : null}
          </div>
          {!preview ? (
            <div
              className="flex flex-col gap-3 p-3"
              aria-busy
              aria-label={t('notifications.loading')}
            >
              {Array.from({ length: 3 }, (_, i) => (
                <div key={i} className="flex flex-col gap-1.5">
                  <Skeleton width="60%" height={12} />
                  <Skeleton height={10} />
                </div>
              ))}
            </div>
          ) : preview.length === 0 ? (
            <div className="flex flex-col items-center gap-2 px-3 py-6 text-sm/normal text-muted-foreground">
              <BellOff size={22} aria-hidden />
              <span>{t('notifications.empty')}</span>
            </div>
          ) : (
            <ul className="m-0 flex max-h-[min(420px,60vh)] list-none flex-col gap-0.5 overflow-y-auto p-1">
              {preview.map((n) => (
                <li key={n.id}>
                  <button
                    type="button"
                    className="flex w-full cursor-pointer appearance-none flex-col items-stretch gap-0.5 rounded-sm border-0 bg-transparent px-3 py-2 text-start text-foreground transition-colors duration-120 ease-out hover:bg-surface-alt focus-visible:bg-surface-alt focus-visible:outline-none"
                    onClick={() => {
                      setOpen(false);
                      if (!n.read) void markRead(n.id);
                      navigate('/notifications');
                    }}
                  >
                    <span className="flex min-w-0 items-center gap-1">
                      {!n.read ? (
                        <span className="size-2 shrink-0 rounded-full bg-success" aria-hidden />
                      ) : null}
                      <span
                        className={cn(
                          'truncate text-sm/normal font-medium',
                          !n.read && 'font-semibold',
                        )}
                        dir="auto"
                      >
                        {n.title}
                      </span>
                    </span>
                    {n.message ? (
                      <span
                        className="line-clamp-2 text-xs/normal wrap-anywhere text-muted-foreground"
                        dir="auto"
                      >
                        {n.message}
                      </span>
                    ) : null}
                    {Number.isNaN(Date.parse(n.createdAt)) ? null : (
                      <time
                        className="text-xs/normal text-muted-foreground opacity-80"
                        dateTime={n.createdAt}
                      >
                        {format.dateTime(n.createdAt, { dateStyle: 'medium', timeStyle: 'short' })}
                      </time>
                    )}
                  </button>
                </li>
              ))}
            </ul>
          )}
          <Link
            to="/notifications"
            className="block border-t border-border px-3 py-2 text-center text-sm/normal font-medium text-primary hover:bg-surface-alt hover:no-underline focus-visible:bg-surface-alt focus-visible:no-underline focus-visible:outline-none"
            onClick={() => setOpen(false)}
          >
            {t('notifications.viewAll')}
          </Link>
        </div>
      ) : null}
    </div>
  );
}
