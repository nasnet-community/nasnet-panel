import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { AnimatePresence, motion, type Variants } from 'motion/react';
import { Plus, Router as RouterIcon, Server } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import {
  Card,
  ConfirmDialog,
  PageHeader,
  PageShell,
  PageSubtitle,
  PageTitle,
  useToast,
} from '@nasnet/ui';
import { api, type Router } from '../api';
import { useRouterStore } from '../state/RouterStoreContext';
import { AppShell } from '../layout/AppShell';
import { BrandSplash } from './splash/BrandSplash';
import { RouterCard } from './RouterCard';
import { RouterListTransfer } from './RouterListTransfer';
import { useRouterStatusPolling } from './useRouterStatusPolling';

const SPLASH_FLAG = 'nasnet:splashSeen';
const CONNECT_DELAY_MS = 2000;
const STATUS_POLL_INTERVAL_MS = 5000;

const listVariants: Variants = {
  hidden: {},
  visible: { transition: { staggerChildren: 0.06, delayChildren: 0.04 } },
};
const cardVariants: Variants = {
  hidden: { opacity: 0, y: 12, scale: 0.98 },
  visible: { opacity: 1, y: 0, scale: 1, transition: { duration: 0.22, ease: 'easeOut' } },
  exit: { opacity: 0, y: -8, scale: 0.98, transition: { duration: 0.14 } },
  hover: { y: -3, transition: { duration: 0.15 } },
};

export function RouterListPage() {
  const navigate = useNavigate();
  const { routers, removeRouter, upsertRouter } = useRouterStore();
  const [initialLoad, setInitialLoad] = useState(true);
  const [pendingRemoval, setPendingRemoval] = useState<Router | null>(null);
  const [connecting, setConnecting] = useState<Router | null>(null);
  const [phase, setPhase] = useState<'splash' | 'ready'>(() => {
    if (typeof window === 'undefined') return 'splash';
    return window.localStorage.getItem(SPLASH_FLAG) ? 'ready' : 'splash';
  });
  const toast = useToast();
  const { t } = useTranslation('routerList');

  const probedIds = useRouterStatusPolling(routers, upsertRouter, {
    intervalMs: STATUS_POLL_INTERVAL_MS,
    enabled: phase === 'ready',
  });

  useEffect(() => {
    let cancelled = false;
    const done = () => {
      if (!cancelled) setInitialLoad(false);
    };
    void api.routers.list().then(done, done);
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    if (!connecting) return;
    const timer = setTimeout(() => {
      navigate(`/router/${connecting.id}`);
    }, CONNECT_DELAY_MS);
    return () => clearTimeout(timer);
  }, [connecting, navigate]);

  useEffect(() => {
    if (phase !== 'splash') return;
    try {
      window.localStorage.setItem(SPLASH_FLAG, '1');
    } catch {
      /* ignore */
    }
    const toReady = setTimeout(() => setPhase('ready'), 4200);
    return () => clearTimeout(toReady);
  }, [phase]);

  const sorted = useMemo(
    () => [...routers].sort((a, b) => a.name.localeCompare(b.name)),
    [routers],
  );

  const goScan = () => navigate('/routers/new?mode=scan');

  const confirmRemove = async () => {
    if (!pendingRemoval) return;
    const target = pendingRemoval;
    setPendingRemoval(null);
    await api.routers.remove(target.id);
    removeRouter(target.id);
    toast.notify({
      title: t('remove.toastTitle'),
      description: t('remove.toastDescription', { name: target.name }),
      tone: 'info',
    });
  };

  const subtitle = routers.length === 0 ? t('page.subtitleEmpty') : t('page.subtitle');

  return (
    <>
      <AnimatePresence mode="wait">
        {phase === 'splash' ? (
          <motion.div
            key="splash"
            className="flex min-h-screen items-center justify-center bg-background p-6"
            exit={{ opacity: 0 }}
            transition={{ duration: 0.45, ease: 'easeOut' }}
          >
            <BrandSplash phase="splash" />
          </motion.div>
        ) : (
          <motion.div
            key="app"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            transition={{ duration: 0.45, ease: 'easeOut' }}
          >
            <AppShell>
              <PageShell>
                <PageHeader>
                  <div>
                    <PageTitle>{t('page.title')}</PageTitle>
                    <PageSubtitle>{subtitle}</PageSubtitle>
                  </div>
                  <RouterListTransfer />
                </PageHeader>

                {initialLoad && routers.length === 0 ? (
                  <Card>
                    <p aria-busy="true">{t('page.loading')}</p>
                  </Card>
                ) : (
                  <motion.div
                    className="grid w-full grid-cols-[repeat(auto-fill,minmax(260px,1fr))] gap-4"
                    initial="hidden"
                    animate="visible"
                    variants={listVariants}
                    layout
                  >
                    <AnimatePresence mode="popLayout">
                      {sorted.map((r) => (
                        <motion.div
                          key={r.id}
                          layout
                          variants={cardVariants}
                          initial="hidden"
                          animate="visible"
                          exit="exit"
                          whileHover="hover"
                        >
                          <RouterCard
                            router={r}
                            isProbed={probedIds.has(r.id)}
                            onOpen={setConnecting}
                            onRemove={setPendingRemoval}
                          />
                        </motion.div>
                      ))}
                      <motion.div
                        key="new-router-tile"
                        layout
                        variants={cardVariants}
                        initial="hidden"
                        animate="visible"
                        whileHover="hover"
                      >
                        <button
                          type="button"
                          className="flex size-full cursor-pointer appearance-none flex-col items-center justify-center gap-2 rounded-lg border-2 border-dashed border-border-strong bg-transparent p-6 text-muted-foreground transition-[border-color,color] duration-120 ease-out hover:border-primary hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                          onClick={goScan}
                          aria-label={t('newTile.ariaLabel')}
                        >
                          <div
                            className="inline-flex size-12 items-center justify-center rounded-full bg-surface-alt text-muted-foreground"
                            aria-hidden
                          >
                            <Plus size={22} />
                          </div>
                          <span className="text-base/normal font-medium">{t('newTile.label')}</span>
                          <span className="text-xs/normal">{t('newTile.hint')}</span>
                        </button>
                      </motion.div>
                    </AnimatePresence>
                  </motion.div>
                )}
              </PageShell>
            </AppShell>
          </motion.div>
        )}
      </AnimatePresence>
      <AnimatePresence>
        {connecting ? (
          <motion.div
            key="connecting-overlay"
            className="fixed inset-0 z-[1000] flex items-center justify-center bg-[rgba(15,23,42,0.45)] p-6 backdrop-blur-[4px]"
            role="status"
            aria-live="polite"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.25, ease: 'easeOut' }}
          >
            <motion.div
              className="flex w-full max-w-[420px] flex-col items-center gap-3 rounded-lg border border-border bg-surface p-6 text-center shadow-lg"
              initial={{ y: 8, opacity: 0 }}
              animate={{ y: 0, opacity: 1 }}
              transition={{ duration: 0.35, ease: 'easeOut' }}
            >
              <div className="mb-3 flex items-center gap-3" aria-hidden>
                <div className="inline-flex size-16 items-center justify-center rounded-full border border-border bg-background text-primary shadow-sm animate-connecting-node">
                  <RouterIcon size={26} />
                </div>
                <div className="relative flex h-1 w-[140px] items-center overflow-hidden rounded-pill bg-border">
                  <span className="absolute -start-6 top-0 h-full w-6 animate-connecting-beam rounded-pill bg-[linear-gradient(90deg,transparent,var(--success),transparent)]" />
                  <span
                    className="absolute -start-6 top-0 h-full w-6 animate-connecting-beam rounded-pill bg-[linear-gradient(90deg,transparent,var(--success),transparent)]"
                    style={{ animationDelay: '0.45s' }}
                  />
                  <span
                    className="absolute -start-6 top-0 h-full w-6 animate-connecting-beam rounded-pill bg-[linear-gradient(90deg,transparent,var(--success),transparent)]"
                    style={{ animationDelay: '0.9s' }}
                  />
                </div>
                <div
                  className="inline-flex size-16 items-center justify-center rounded-full border border-border bg-background text-primary shadow-sm animate-connecting-node"
                  style={{ animationDelay: '0.7s' }}
                >
                  <Server size={26} />
                </div>
              </div>
              <div className="text-lg/normal font-semibold text-foreground">
                {t('connecting.title', { name: connecting.name })}
              </div>
              <div className="text-sm/normal text-muted-foreground">
                {t('connecting.subtitle', { host: connecting.host })}
              </div>
              <div
                className="mt-3 h-[3px] w-[200px] overflow-hidden rounded-pill bg-border"
                aria-hidden
              >
                <span className="block h-full w-2/5 animate-connecting-bar rounded-pill bg-[#16a34a]" />
              </div>
            </motion.div>
          </motion.div>
        ) : null}
      </AnimatePresence>
      <ConfirmDialog
        open={!!pendingRemoval}
        title={t('remove.title')}
        description={
          pendingRemoval
            ? t('remove.description', { name: pendingRemoval.name, host: pendingRemoval.host })
            : undefined
        }
        confirmLabel={t('remove.confirm')}
        destructive
        onConfirm={confirmRemove}
        onCancel={() => setPendingRemoval(null)}
      />
    </>
  );
}
