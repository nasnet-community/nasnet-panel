export type Tone = 'primary' | 'info' | 'success' | 'warning';

// The icon colour for each stat tone.
export const toneClass = (tone: Tone): string =>
  tone === 'info'
    ? 'text-info'
    : tone === 'success'
      ? 'text-success'
      : tone === 'warning'
        ? 'text-warning'
        : 'text-primary';

export const ICON_TONE = 'inline-flex items-center justify-center';
