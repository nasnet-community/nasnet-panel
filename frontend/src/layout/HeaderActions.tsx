import { useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import {
  Bell,
  ChevronDown,
  DatabaseBackup,
  KeyRound,
  LogOut,
  Menu,
  Moon,
  Settings,
  Sun,
} from 'lucide-react';
import { cn } from '@nasnet-community/ui';
import { useAppTheme } from '../state/ThemeContext';
import { ChangePasswordDialog } from './ChangePasswordDialog';
import { LanguageSwitcher } from './LanguageSwitcher';
import { NotificationsBell } from './NotificationsBell';
import type { RouterSection } from './routerSections';

export interface HeaderActionsProps {
  routerName?: string;
  routerId?: string;
  sections?: RouterSection[];
  activeSectionId?: string;
}

const focusRing =
  'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary';
const menuItem =
  'flex cursor-pointer appearance-none items-center gap-2 rounded-sm border-0 bg-transparent px-3 py-2 text-start text-sm/normal text-foreground transition-colors duration-120 ease-out hover:bg-surface-alt focus-visible:bg-surface-alt focus-visible:outline-none';
const menuDivider = 'my-1 h-px bg-border';
const chevronOpen = 'rotate-180 transition-transform duration-120 ease-out';
const themeLabel = cn(
  'inline-flex cursor-pointer appearance-none items-center gap-1 rounded-sm border-0 bg-transparent px-1.5 py-0.5 text-sm/normal font-medium text-muted-foreground transition-colors duration-120 ease-out hover:text-foreground',
  focusRing,
);
const themeLabelActive = 'font-semibold text-foreground';

export function HeaderActions({
  routerName,
  routerId,
  sections,
  activeSectionId,
}: HeaderActionsProps) {
  const { preference, resolved, setPreference } = useAppTheme();
  const navigate = useNavigate();
  const { t } = useTranslation('layout');
  const location = useLocation();
  const hideSessionActions = location.pathname === '/' || location.pathname === '/routers/new';
  const [open, setOpen] = useState(false);
  const [expandedSectionId, setExpandedSectionId] = useState<string | null>(null);
  const [passwordDialogOpen, setPasswordDialogOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const handlePointer = (e: PointerEvent) => {
      if (!menuRef.current?.contains(e.target as Node)) setOpen(false);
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

  useEffect(() => {
    if (!open) setExpandedSectionId(null);
  }, [open]);

  const isLight = preference === 'light' || (preference === 'system' && resolved === 'light');

  const goAndClose = (path: string) => () => {
    setOpen(false);
    navigate(path);
  };

  if (hideSessionActions) {
    return (
      <div className="inline-flex items-center gap-2">
        <LanguageSwitcher />
        <button
          type="button"
          className={cn(
            'relative inline-flex size-9 cursor-pointer appearance-none items-center justify-center rounded-md border-0 bg-transparent text-foreground transition-colors duration-120 ease-out hover:bg-surface-alt',
            focusRing,
            !isLight &&
              "text-muted-foreground after:pointer-events-none after:absolute after:top-1/2 after:left-1/2 after:h-[1.5px] after:w-[22px] after:-translate-1/2 after:-rotate-45 after:bg-current after:content-['']",
          )}
          aria-label={isLight ? t('theme.lightOn') : t('theme.lightOff')}
          aria-pressed={isLight}
          title={isLight ? t('theme.switchToDark') : t('theme.switchToLight')}
          onClick={() => setPreference(isLight ? 'dark' : 'light')}
        >
          <Sun size={16} aria-hidden />
        </button>
      </div>
    );
  }

  return (
    <div className="inline-flex items-center gap-2">
      <LanguageSwitcher />
      <NotificationsBell />
      <div className="relative inline-flex" ref={menuRef}>
        <button
          type="button"
          className={cn(
            'inline-flex h-9 cursor-pointer appearance-none items-center gap-2 rounded-md border border-border bg-surface px-3 text-sm/normal font-medium text-foreground transition-[background-color,border-color] duration-120 ease-out hover:bg-surface-alt aria-expanded:border-primary aria-expanded:bg-surface-alt',
            focusRing,
            'max-[768px]:size-10 max-[768px]:justify-center max-[768px]:border-0 max-[768px]:bg-transparent max-[768px]:p-0 max-[768px]:aria-expanded:border-transparent max-[768px]:aria-expanded:bg-surface-alt',
          )}
          aria-haspopup="menu"
          aria-expanded={open}
          aria-label={t('menu.open')}
          onClick={() => setOpen((v) => !v)}
        >
          <span className="inline-flex items-center gap-2 max-[768px]:hidden">
            {routerName ? (
              <>
                <span
                  className="relative inline-block size-2 shrink-0 rounded-full bg-success after:absolute after:inset-0 after:animate-online-pulse after:rounded-full after:bg-success after:opacity-60 after:content-['']"
                  aria-label={t('menu.online')}
                  role="status"
                />
                <span className="max-w-[180px] truncate">{routerName}</span>
              </>
            ) : null}
            <ChevronDown size={14} aria-hidden className={open ? chevronOpen : undefined} />
          </span>
          <Menu size={20} aria-hidden className="hidden max-[768px]:inline-flex" />
        </button>
        {open ? (
          <div
            className="absolute end-0 top-[calc(100%+6px)] z-20 flex min-w-[220px] flex-col gap-0.5 rounded-md border border-border bg-surface p-1 shadow-md"
            role="menu"
          >
            {sections && routerId ? (
              <div className="hidden max-[768px]:flex max-[768px]:flex-col max-[768px]:gap-0.5">
                {sections.map((s) => {
                  const item = (
                    <button
                      key={s.id}
                      type="button"
                      role="menuitem"
                      disabled={s.disabled}
                      className={cn(
                        menuItem,
                        s.id === activeSectionId &&
                          'bg-surface-alt font-semibold text-foreground shadow-[inset_2px_0_0_var(--success)] rtl:shadow-[inset_-2px_0_0_var(--success)]',
                      )}
                      onClick={goAndClose(`/router/${routerId}${s.path ? `/${s.path}` : ''}`)}
                    >
                      {s.icon}
                      <span>{s.label}</span>
                    </button>
                  );
                  if (!s.menu?.length) return item;
                  const expanded = expandedSectionId === s.id;
                  return (
                    <div key={s.id} role="presentation" className="flex flex-col">
                      <div
                        role="presentation"
                        className="flex items-stretch [&>:first-child]:min-w-0 [&>:first-child]:flex-1"
                      >
                        {item}
                        <button
                          type="button"
                          className="flex min-w-11 cursor-pointer appearance-none items-center justify-center rounded-sm border-0 bg-transparent text-muted-foreground transition-colors duration-120 ease-out hover:bg-surface-alt hover:text-foreground focus-visible:bg-surface-alt focus-visible:text-foreground focus-visible:outline-none"
                          aria-expanded={expanded}
                          aria-label={t('menu.showSubmenu', { label: s.label })}
                          onClick={() => setExpandedSectionId(expanded ? null : s.id)}
                        >
                          <ChevronDown
                            size={16}
                            aria-hidden
                            className={expanded ? chevronOpen : undefined}
                          />
                        </button>
                      </div>
                      {expanded ? (
                        <div role="presentation" className="flex flex-col ps-3">
                          {s.menu.map((m) => (
                            <a
                              key={m.id}
                              role="menuitem"
                              href={m.href}
                              target="_blank"
                              rel="noopener noreferrer"
                              className="flex min-h-11 items-center rounded-sm px-3 py-2 text-sm/normal text-muted-foreground! no-underline! transition-colors duration-120 ease-out hover:bg-surface-alt hover:text-foreground! focus-visible:bg-surface-alt focus-visible:text-foreground! focus-visible:outline-none"
                              onClick={() => setOpen(false)}
                            >
                              {m.label}
                            </a>
                          ))}
                        </div>
                      ) : null}
                    </div>
                  );
                })}
                <div className={menuDivider} role="separator" />
              </div>
            ) : null}
            <div className="flex items-center justify-center gap-2 px-3 py-2">
              <button
                type="button"
                className={cn(themeLabel, !isLight && themeLabelActive)}
                onClick={() => setPreference('dark')}
              >
                <Moon size={14} aria-hidden />
                <span>{t('theme.dark')}</span>
              </button>
              <button
                type="button"
                role="switch"
                aria-checked={isLight}
                aria-label={t('theme.toggle')}
                className={cn(
                  'relative h-5 w-[34px] cursor-pointer appearance-none rounded-pill border border-border bg-surface-alt p-0 transition-[background-color,border-color] duration-120 ease-out',
                  focusRing,
                  isLight && 'border-success bg-success',
                )}
                onClick={() => setPreference(isLight ? 'dark' : 'light')}
              >
                <span
                  className={cn(
                    'absolute start-0.5 top-0.5 size-3.5 rounded-full bg-muted-foreground transition-[translate,background-color] duration-120 ease-out',
                    isLight && 'translate-x-3.5 bg-white rtl:-translate-x-3.5',
                  )}
                  aria-hidden
                />
              </button>
              <button
                type="button"
                className={cn(themeLabel, isLight && themeLabelActive)}
                onClick={() => setPreference('light')}
              >
                <Sun size={14} aria-hidden />
                <span>{t('theme.light')}</span>
              </button>
            </div>
            <div className={menuDivider} role="separator" />
            <button
              type="button"
              role="menuitem"
              className={menuItem}
              onClick={goAndClose('/updates')}
            >
              <Bell size={16} aria-hidden />
              <span>{t('menu.updates')}</span>
            </button>
            {routerId ? (
              <>
                <button
                  type="button"
                  role="menuitem"
                  className={menuItem}
                  onClick={goAndClose(`/router/${routerId}/settings`)}
                >
                  <Settings size={16} aria-hidden />
                  <span>{t('menu.settings')}</span>
                </button>
                <button
                  type="button"
                  role="menuitem"
                  className={menuItem}
                  onClick={goAndClose(`/router/${routerId}/backups`)}
                >
                  <DatabaseBackup size={16} aria-hidden />
                  <span>{t('menu.backups')}</span>
                </button>
              </>
            ) : null}
            <button
              type="button"
              role="menuitem"
              className={menuItem}
              onClick={() => {
                setOpen(false);
                setPasswordDialogOpen(true);
              }}
            >
              <KeyRound size={16} aria-hidden />
              <span>{t('menu.changePassword')}</span>
            </button>
            <button type="button" role="menuitem" className={menuItem} onClick={goAndClose('/')}>
              <LogOut size={16} aria-hidden />
              <span>{t('menu.logout')}</span>
            </button>
          </div>
        ) : null}
        <ChangePasswordDialog
          open={passwordDialogOpen}
          onClose={() => setPasswordDialogOpen(false)}
        />
      </div>
    </div>
  );
}
