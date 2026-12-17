// Class strings shared by the Overview tab's cards (OverviewTab and the overview-panel cards).

export const NETWORK_CARD = 'flex min-h-[220px] flex-col gap-2 p-4';
export const TRAFFIC_CARD = 'flex flex-col gap-3 p-4';
export const NETWORK_CARD_HEADER = 'flex flex-wrap items-center justify-between gap-2';
export const NETWORK_CARD_TITLE = 'inline-flex items-center gap-2.5 font-semibold';

const ICON_CIRCLE_BASE = 'inline-flex size-8 items-center justify-center';
export const ICON_CIRCLE = `${ICON_CIRCLE_BASE} text-muted-foreground`;
export const ICON_CIRCLE_INFO = `${ICON_CIRCLE_BASE} text-info`;
export const ICON_CIRCLE_SUCCESS = `${ICON_CIRCLE_BASE} text-success`;

export const NETWORK_EMPTY =
  'flex flex-1 flex-col items-center justify-center gap-2.5 text-sm/normal text-muted-foreground';

export const ROW_LIST = 'flex max-h-[260px] flex-col overflow-x-hidden overflow-y-auto';
export const ROW =
  'flex min-w-0 items-center gap-2 py-2 pl-3 not-last:border-b not-last:border-dashed not-last:border-border';
// A row whose address wraps onto its own line under the name.
export const ADDRESS_ROW = `${ROW} flex-wrap gap-y-0`;
export const ROW_NAME = 'min-w-0 flex-[0_1_auto] truncate font-medium';
export const ADDRESS_ROW_NAME = 'min-w-0 flex-1 truncate font-medium';
