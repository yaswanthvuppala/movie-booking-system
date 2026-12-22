// Shared iOS-inspired spring physics & liquid-glass motion tokens for CineBook.
// Only GPU-composited properties (transform, opacity, backdrop-filter) are animated.

export const EASE_IOS_SHEET = [0.32, 0.72, 0, 1];
export const EASE_IOS_MICRO = [0.25, 0.46, 0.45, 0.94];

export const SPRING_SHEET = {
  type: 'spring',
  stiffness: 380,
  damping: 32,
  mass: 0.9,
};

export const SPRING_PILL = {
  type: 'spring',
  stiffness: 420,
  damping: 34,
  mass: 0.85,
};

export const SPRING_PRESS = {
  type: 'spring',
  stiffness: 520,
  damping: 30,
  mass: 0.7,
};

export const TAP_SCALE = { scale: 0.97 };

export const PAGE_VARIANTS = {
  initial: { opacity: 0, y: 12 },
  animate: {
    opacity: 1,
    y: 0,
    transition: {
      opacity: { duration: 0.24, ease: EASE_IOS_MICRO },
      y: SPRING_SHEET,
    },
  },
  exit: {
    opacity: 0,
    y: -8,
    transition: { duration: 0.16, ease: EASE_IOS_MICRO },
  },
};

export const BACKDROP_VARIANTS = {
  initial: {
    opacity: 0,
    backdropFilter: 'blur(0px) saturate(100%)',
    WebkitBackdropFilter: 'blur(0px) saturate(100%)',
  },
  animate: {
    opacity: 1,
    backdropFilter: 'blur(20px) saturate(180%)',
    WebkitBackdropFilter: 'blur(20px) saturate(180%)',
    transition: { duration: 0.28, ease: EASE_IOS_SHEET },
  },
  exit: {
    opacity: 0,
    backdropFilter: 'blur(0px) saturate(100%)',
    WebkitBackdropFilter: 'blur(0px) saturate(100%)',
    transition: { duration: 0.2, ease: EASE_IOS_MICRO },
  },
};

export const MODAL_VARIANTS = {
  initial: { opacity: 0, scale: 0.96, y: 14 },
  animate: {
    opacity: 1,
    scale: 1,
    y: 0,
    transition: {
      opacity: { duration: 0.22, ease: EASE_IOS_MICRO },
      scale: SPRING_SHEET,
      y: SPRING_SHEET,
    },
  },
  exit: {
    opacity: 0,
    scale: 0.96,
    y: 10,
    transition: { duration: 0.18, ease: EASE_IOS_SHEET },
  },
};

export const POPOVER_VARIANTS = {
  initial: (placement = 'bottom') => ({
    opacity: 0,
    scale: 0.96,
    y: placement === 'top' ? 6 : -6,
  }),
  animate: {
    opacity: 1,
    scale: 1,
    y: 0,
    transition: {
      opacity: { duration: 0.18, ease: EASE_IOS_MICRO },
      scale: SPRING_SHEET,
      y: SPRING_SHEET,
    },
  },
  exit: (placement = 'bottom') => ({
    opacity: 0,
    scale: 0.96,
    y: placement === 'top' ? 4 : -4,
    transition: { duration: 0.14, ease: EASE_IOS_MICRO },
  }),
};

export const DRAWER_VARIANTS = {
  initial: { opacity: 0, scale: 0.98, y: -8 },
  animate: {
    opacity: 1,
    scale: 1,
    y: 0,
    transition: {
      opacity: { duration: 0.2, ease: EASE_IOS_MICRO },
      scale: SPRING_SHEET,
      y: SPRING_SHEET,
    },
  },
  exit: {
    opacity: 0,
    scale: 0.98,
    y: -6,
    transition: { duration: 0.15, ease: EASE_IOS_MICRO },
  },
};

export const PANEL_VARIANTS = {
  initial: { opacity: 0, y: 8 },
  animate: {
    opacity: 1,
    y: 0,
    transition: {
      opacity: { duration: 0.2, ease: EASE_IOS_MICRO },
      y: SPRING_SHEET,
    },
  },
  exit: {
    opacity: 0,
    y: -6,
    transition: { duration: 0.14, ease: EASE_IOS_MICRO },
  },
};
