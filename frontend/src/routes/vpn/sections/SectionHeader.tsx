import type { ReactNode } from 'react';
import { Plus } from 'lucide-react';
import { useFormat } from '../../../utils/useFormat';
import { Badge, Button, CardDescription, CardHeader, CardTitle, Input } from '@nasnet/ui';

interface Action {
  label: string;
  disabled?: boolean;
  onClick: () => void;
  variant?: 'primary' | 'secondary' | 'ghost' | 'danger' | 'success';
  showPlus?: boolean;
  icon?: ReactNode;
}

interface Props {
  title: string;
  count?: number;
  description: string;
  search?: {
    value: string;
    placeholder: string;
    ariaLabel: string;
    onChange: (value: string) => void;
  };
  action?: Action;
  extraActions?: Action[];
  filters?: ReactNode;
}

export function SectionHeader({
  title,
  count,
  description,
  search,
  action,
  extraActions,
  filters,
}: Props) {
  const format = useFormat();
  const actions = [...(extraActions ?? []), ...(action ? [action] : [])];
  return (
    <CardHeader className="flex-row items-start justify-between gap-3 max-[640px]:flex-col max-[640px]:items-stretch [&>:first-child]:min-w-0">
      <div>
        <CardTitle>
          {title}
          {count !== undefined ? (
            <>
              {' '}
              <Badge tone="info">{format.number(count)}</Badge>
            </>
          ) : null}
        </CardTitle>
        <CardDescription>{description}</CardDescription>
      </div>
      <div className="flex flex-wrap items-center justify-end gap-2 max-[640px]:justify-start">
        {filters}
        {search ? (
          <Input
            className="w-[200px] min-w-[160px] max-[640px]:w-full max-[640px]:min-w-0 max-[640px]:flex-[1_1_100%]"
            value={search.value}
            onChange={(e) => search.onChange(e.target.value)}
            placeholder={search.placeholder}
            aria-label={search.ariaLabel}
          />
        ) : null}
        {actions.map((a) => (
          <Button
            key={a.label}
            variant={a.variant ?? (a === action ? 'success' : 'secondary')}
            onClick={a.onClick}
            disabled={a.disabled}
          >
            {a.icon ??
              (a.showPlus !== false && a === action ? <Plus size={14} aria-hidden /> : null)}{' '}
            {a.label}
          </Button>
        ))}
      </div>
    </CardHeader>
  );
}
