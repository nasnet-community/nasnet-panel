import { motion, type Variants } from 'motion/react';
import { useTranslation } from 'react-i18next';

interface BrandSplashProps {
  phase: 'splash' | 'docked';
}

const wrapVariants: Variants = {
  splash: {
    justifyContent: 'center',
    minHeight: '78vh',
    flexDirection: 'column',
    textAlign: 'center',
    gap: 28,
  },
  docked: {
    justifyContent: 'flex-start',
    minHeight: 0,
    flexDirection: 'row',
    textAlign: 'start',
    gap: 16,
  },
};

const logoVariants: Variants = {
  splash: { width: 120, height: 120 },
  docked: { width: 44, height: 44 },
};

const titleVariants: Variants = {
  splash: { fontSize: 64, letterSpacing: '0.04em' },
  docked: { fontSize: 24, letterSpacing: '0.02em' },
};

const transition = { duration: 0.7, ease: [0.22, 1, 0.36, 1] as [number, number, number, number] };

export function BrandSplash({ phase }: BrandSplashProps) {
  const { t } = useTranslation('layout');
  return (
    <motion.div
      className="flex w-full items-center gap-4"
      layout
      initial={phase}
      animate={phase}
      variants={wrapVariants}
      transition={transition}
    >
      <motion.img
        className="block rounded-full border border-border object-cover shadow-sm"
        src="/favicon.png"
        alt={t('brand.logoAlt')}
        variants={logoVariants}
        transition={transition}
      />
      <motion.div className="flex min-w-0 flex-col" layout>
        <motion.h1
          className="m-0 leading-none font-bold tracking-[0.02em] text-foreground uppercase rtl:tracking-normal"
          variants={titleVariants}
          transition={transition}
        >
          {t('brand.title')}
        </motion.h1>
      </motion.div>
    </motion.div>
  );
}
