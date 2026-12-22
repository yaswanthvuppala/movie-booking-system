import { motion } from 'framer-motion';
import { EASE_IOS_MICRO, SPRING_SHEET } from '../../lib/motion';

const ALERT_STYLES = {
  error: {
    box: 'bg-danger-container border-danger/35 text-on-danger-container',
    icon: 'error',
  },
  success: {
    box: 'bg-success-container border-success/35 text-on-success-container',
    icon: 'check_circle',
  },
  warning: {
    box: 'bg-warning-container border-warning/35 text-on-warning-container',
    icon: 'warning',
  },
  info: {
    box: 'bg-primary-container border-primary/35 text-on-primary-container',
    icon: 'info',
  },
};

export default function Alert({ type = 'info', children, className = '' }) {
  if (!children) return null;
  const style = ALERT_STYLES[type] || ALERT_STYLES.info;

  return (
    <motion.div
      role={type === 'error' ? 'alert' : 'status'}
      initial={{ opacity: 0, y: -6, scale: 0.985 }}
      animate={{
        opacity: 1,
        y: 0,
        scale: 1,
        transition: {
          opacity: { duration: 0.2, ease: EASE_IOS_MICRO },
          y: SPRING_SHEET,
          scale: SPRING_SHEET,
        },
      }}
      style={{
        backdropFilter: 'blur(20px) saturate(180%)',
        WebkitBackdropFilter: 'blur(20px) saturate(180%)',
      }}
      className={`rounded border px-4 py-3.5 flex items-start gap-3 font-body text-body-md ${style.box} ${className}`}
    >
      <span className="material-symbols-outlined text-[20px] shrink-0 mt-0.5" aria-hidden="true">
        {style.icon}
      </span>
      <div className="flex-1">{children}</div>
    </motion.div>
  );
}
