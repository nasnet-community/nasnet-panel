import { useTranslation } from 'react-i18next';
import { cn } from '@nasnet-community/ui';
import { nodeIcon, nodeSubLabel } from './icons';
import { NODE_BOX_H, NODE_BOX_W, nodeLabel, type Positioned } from './layout';

// Node content lives in an SVG <foreignObject>. Safari draws positioned, transformed or
// semi-transparent content there relative to the whole SVG instead of the node, so nodes
// use plain flow layout only: no position, transform or opacity inside. The 47px top
// padding puts the 56px circle's centre on the box's centre, where the edges meet it.
const BUBBLE =
  'flex size-full flex-col items-center justify-start border-0 bg-transparent p-0 pt-[47px] text-center [font:inherit] text-inherit';
const CLICKABLE =
  'group/node cursor-pointer focus-visible:rounded-md focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-info';

interface NodeBubbleProps {
  node: Positioned;
  onSelect: ((node: Positioned) => void) | undefined;
}

export function NodeBubble({ node, onSelect }: NodeBubbleProps) {
  // Hover and focus on a clickable bubble ring its icon.
  const iconClass = cn(
    'flex size-14 items-center justify-center rounded-full border transition-[box-shadow,border-color,color] duration-120 ease-[ease-out]',
    'group-hover/node:border-foreground group-hover/node:text-foreground group-hover/node:shadow-[0_0_0_3px_color-mix(in_srgb,var(--foreground)_15%,transparent)]',
    'group-focus-visible/node:border-foreground group-focus-visible/node:text-foreground group-focus-visible/node:shadow-[0_0_0_3px_color-mix(in_srgb,var(--foreground)_15%,transparent)]',
    node.isActive
      ? 'border-success/60 bg-[color-mix(in_srgb,var(--success)_8%,var(--surface-alt))] text-success'
      : node.kind === 'wan' || node.kind === 'vpn'
        ? // Faded with colour rather than opacity (see BUBBLE).
          'border-border/55 bg-surface-alt/55 text-foreground/55'
        : 'border-border bg-surface-alt text-foreground',
  );
  const { t } = useTranslation('internet');
  const label = nodeLabel(node);
  const sub = nodeSubLabel(node);
  const inner = (
    <>
      <div className={iconClass}>{nodeIcon(node)}</div>
      <div className="mt-4 flex w-full flex-col items-center gap-0.5">
        <div
          className={cn(
            'text-center text-xs/[1.1] font-semibold tracking-[0.02em] whitespace-nowrap text-foreground [unicode-bidi:plaintext] rtl:tracking-normal',
            // The router's vertical links run behind its label, so the label paints over them.
            node.kind === 'router' && 'bg-surface px-1.5',
          )}
        >
          {label}
        </div>
        {sub ? (
          <div className="text-[10px]/none whitespace-nowrap text-muted-foreground [unicode-bidi:plaintext]">
            {sub}
          </div>
        ) : null}
      </div>
    </>
  );
  return (
    <foreignObject
      x={node.x - NODE_BOX_W / 2}
      y={node.y - NODE_BOX_H / 2}
      width={NODE_BOX_W}
      height={NODE_BOX_H}
    >
      {onSelect ? (
        <button
          type="button"
          className={cn(BUBBLE, CLICKABLE)}
          onClick={() => onSelect(node)}
          aria-label={t('internet.nodes.configure', { name: label })}
        >
          {inner}
        </button>
      ) : (
        <div className={BUBBLE}>{inner}</div>
      )}
    </foreignObject>
  );
}
