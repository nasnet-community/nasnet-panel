import { ChevronLeft, ChevronRight } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Button } from '@nasnet/ui';
import { useFormat } from '../../utils/useFormat';

export interface PaginationControlsProps {
  page: number;
  totalPages: number;
  total: number;
  pageSize: number;
  onPrev: () => void;
  onNext: () => void;
}

export function PaginationControls({
  page,
  totalPages,
  total,
  pageSize,
  onPrev,
  onNext,
}: PaginationControlsProps) {
  const { t } = useTranslation('vpn');
  const format = useFormat();
  if (total <= pageSize) return null;
  return (
    <div className="mt-2 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-3">
      <span className="text-sm/normal text-muted-foreground">
        {t('pagination.showing', {
          from: format.number((page - 1) * pageSize + 1),
          to: format.number(Math.min(page * pageSize, total)),
          total: format.number(total),
        })}
      </span>
      <div className="flex items-center gap-2">
        <Button
          size="sm"
          variant="secondary"
          onClick={onPrev}
          disabled={page <= 1}
          aria-label={t('pagination.previousPage')}
        >
          <ChevronLeft size={14} aria-hidden className="rtl-flip" /> {t('pagination.prev')}
        </Button>
        <span className="min-w-[100px] text-center text-sm/normal text-muted-foreground tabular-nums">
          {t('pagination.page', { page: format.number(page), total: format.number(totalPages) })}
        </span>
        <Button
          size="sm"
          variant="secondary"
          onClick={onNext}
          disabled={page >= totalPages}
          aria-label={t('pagination.nextPage')}
        >
          {t('pagination.next')} <ChevronRight size={14} aria-hidden className="rtl-flip" />
        </Button>
      </div>
    </div>
  );
}
