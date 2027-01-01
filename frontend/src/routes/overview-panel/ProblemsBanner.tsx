import { useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { CircleAlert } from 'lucide-react';
import { Button } from '@nasnet/ui';
import { cn } from '@nasnet-community/ui';
import { useNotifications } from '../../state/NotificationsContext';
import { isOpenProblem, useNotificationText } from '../../utils/useNotificationText';

/** Shows the problem the hourly checks found, until it is solved. */
export function ProblemsBanner({ routerId }: { routerId?: string }) {
  const { notifications } = useNotifications();
  const { t } = useTranslation('overview');
  const textOf = useNotificationText();
  const navigate = useNavigate();

  const problems = notifications?.filter(isOpenProblem) ?? [];
  if (!routerId || problems.length === 0) return null;

  // The list is newest first, and a check adds its root cause first.
  const oldestFirst = [...problems].reverse();
  const main = oldestFirst.find((n) => n.severity === 'critical') ?? oldestFirst[0];
  const critical = main.severity === 'critical';

  return (
    <div
      role="status"
      data-testid="problems-banner"
      className={cn(
        'flex flex-wrap items-center justify-between gap-3 rounded-md border bg-surface p-3',
        critical ? 'border-destructive' : 'border-warning',
      )}
    >
      <span className="flex min-w-0 flex-[1_1_240px] items-center gap-2 text-sm text-foreground">
        <CircleAlert
          size={18}
          className={cn('shrink-0', critical ? 'text-destructive' : 'text-warning')}
          aria-hidden
        />
        <span>
          <span className="font-semibold">{textOf(main).title}</span>
          {problems.length > 1 ? (
            <span className="text-muted-foreground">
              {' '}
              {t('problemsBanner.more', { count: problems.length - 1 })}
            </span>
          ) : null}
        </span>
      </span>
      <Button
        variant="secondary"
        size="sm"
        onClick={() => navigate(`/router/${routerId}/diagnostics`, { state: { runChecks: true } })}
      >
        {t('problemsBanner.details')}
      </Button>
    </div>
  );
}
