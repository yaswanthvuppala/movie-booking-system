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
    <div
      role={type === 'error' ? 'alert' : 'status'}
      className={`rounded border backdrop-blur-md px-4 py-3.5 flex items-start gap-3 font-body text-body-md ${style.box} ${className}`}
    >
      <span className="material-symbols-outlined text-[20px] shrink-0 mt-0.5" aria-hidden="true">
        {style.icon}
      </span>
      <div className="flex-1">{children}</div>
    </div>
  );
}
