import { useState } from 'react';
import { useParams } from 'react-router-dom';
import { Check, Lock, Sparkles } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Button, Dialog, useToast } from '@nasnet/ui';
import { claimNasnetVpn, type ClaimVpnChange } from '../../../../api';
import { useSession } from '../../../../state/SessionContext';
import { useRouter } from '../../../../state/RouterStoreContext';

interface Props {
  open: boolean;
  onClose: () => void;
  onClaimed: (changes: ClaimVpnChange[]) => void;
}

export function HyperSpeedClaimDialog({ open, onClose, onClaimed }: Props) {
  const { t } = useTranslation('easyConfig');
  const { id: routerId } = useParams<{ id: string }>();
  const { getCredentials } = useSession();
  const router = useRouter(routerId);
  const [loading, setLoading] = useState(false);
  const toast = useToast();

  const claim = async () => {
    const creds = routerId ? getCredentials(routerId) : undefined;
    const host = router?.host;
    if (!creds || !host) {
      toast.notify({
        title: t('hyperSpeed.toast.missingTitle'),
        description: t('hyperSpeed.toast.missingDescription'),
        tone: 'danger',
      });
      return;
    }

    setLoading(true);
    try {
      const data = await claimNasnetVpn({ host, ...creds });
      const count = (action: ClaimVpnChange['action']) =>
        data.changes.filter((c) => c.action === action).length;
      onClaimed(data.changes);
      toast.notify({
        title: t('hyperSpeed.toast.successTitle'),
        description: data.changes.length
          ? t('hyperSpeed.toast.summary', { added: count('added'), deleted: count('deleted') })
          : t('hyperSpeed.toast.upToDate'),
        tone: 'success',
      });
      onClose();
    } catch (err) {
      const message = (err as Error).message || t('hyperSpeed.toast.fallbackError');
      toast.notify({
        title: t('hyperSpeed.toast.failedTitle'),
        description: message,
        tone: 'danger',
      });
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog
      open={open}
      onClose={loading ? () => undefined : onClose}
      size="md"
      labelledBy="hyper-speed-title"
      footer={
        <>
          <Button variant="ghost" onClick={onClose} disabled={loading}>
            {t('hyperSpeed.cancel')}
          </Button>
          <Button variant="success" onClick={claim} loading={loading}>
            <Sparkles size={14} strokeWidth={2} /> {t('hyperSpeed.claim')}
          </Button>
        </>
      }
    >
      <div className="relative -mx-3 -mt-3 mb-3 flex flex-col gap-2 overflow-hidden rounded-md bg-[linear-gradient(120deg,#4338ca_0%,#7c3aed_50%,#a855f7_100%)] p-4 text-[#f4f4f5]">
        <span className="inline-flex items-center gap-2 text-sm/normal">
          <span className="rounded-pill bg-[#fbbf24] px-2.5 py-1 text-xs/normal font-semibold tracking-[0.04em] text-[#1f2937] uppercase">
            {t('hyperSpeed.hotDeal')}
          </span>
          <span>{t('hyperSpeed.availableNow')}</span>
        </span>
        <h3 id="hyper-speed-title" className="m-0 text-xl leading-[1.2] font-semibold text-white">
          {t('hyperSpeed.title')}
        </h3>
        <p className="m-0 text-sm/normal text-[rgba(244,244,245,0.85)]">
          {t('hyperSpeed.subtitle')}
        </p>
      </div>
      <div className="flex flex-col gap-3">
        <ul className="m-0 grid list-none grid-cols-[repeat(2,1fr)] gap-x-3 gap-y-1 p-0 text-sm/normal text-muted-foreground">
          <li className="inline-flex items-center gap-1.5">
            <Check size={14} strokeWidth={2.5} className="text-success" />
            {t('hyperSpeed.bullets.bandwidth')}
          </li>
          <li className="inline-flex items-center gap-1.5">
            <Check size={14} strokeWidth={2.5} className="text-success" />
            {t('hyperSpeed.bullets.throttling')}
          </li>
          <li className="inline-flex items-center gap-1.5">
            <Check size={14} strokeWidth={2.5} className="text-success" />
            {t('hyperSpeed.bullets.servers')}
          </li>
          <li className="inline-flex items-center gap-1.5">
            <Check size={14} strokeWidth={2.5} className="text-success" />
            {t('hyperSpeed.bullets.autoConfig')}
          </li>
        </ul>
        <p className="m-0 inline-flex items-center gap-1.5">
          <Lock size={14} strokeWidth={2} />
          {t('hyperSpeed.validity')}
        </p>
      </div>
    </Dialog>
  );
}
