import { Sparkles } from 'lucide-react';

interface Props {
  onClick: () => void;
  ariaLabel: string;
}

export function GenerateButton({ onClick, ariaLabel }: Props) {
  return (
    <button
      type="button"
      className="inline-flex size-9 shrink-0 cursor-pointer appearance-none items-center justify-center rounded-sm border border-border bg-surface p-0 text-muted-foreground transition-[color,border-color,background] duration-120 ease-[ease-out] not-disabled:hover:border-border-strong not-disabled:hover:text-foreground focus-visible:border-border-strong focus-visible:shadow-[0_0_0_2px_color-mix(in_srgb,var(--success)_24%,transparent)] focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
      onClick={(e) => {
        onClick();
        e.currentTarget.blur();
      }}
      aria-label={ariaLabel}
      title={ariaLabel}
    >
      <Sparkles size={16} strokeWidth={1.75} />
    </button>
  );
}
