import React from 'react';
import { Skeleton as UISkeleton } from '@nasnet-community/ui';

export interface SkeletonProps extends React.HTMLAttributes<HTMLDivElement> {
  width?: string | number;
  height?: string | number;
  radius?: string | number;
}

const toSize = (v: string | number | undefined): string | undefined =>
  typeof v === 'number' ? `${v}px` : v;

export const Skeleton: React.FC<SkeletonProps> = ({
  width,
  height = 16,
  radius,
  style,
  ...rest
}) => (
  <UISkeleton
    style={{
      width: toSize(width) ?? '100%',
      height: toSize(height),
      borderRadius: toSize(radius),
      ...style,
    }}
    {...rest}
  />
);
