const BADGE_STYLES = {
  ACTIVE: 'bg-success-container text-on-success-container border-success/35',
  CONFIRMED: 'bg-success-container text-on-success-container border-success/35',
  available: 'bg-success-container text-on-success-container border-success/35',
  CUSTOMER: 'bg-cyan/10 text-cyan border-cyan/30',

  PENDING: 'bg-warning-container text-on-warning-container border-warning/35',
  PENDING_APPROVAL: 'bg-warning-container text-on-warning-container border-warning/35',
  held: 'bg-warning-container text-on-warning-container border-warning/35',
  PARTNER: 'bg-warning-container text-on-warning-container border-warning/35',

  EXPIRED: 'bg-danger-container text-on-danger-container border-danger/35',
  SUSPENDED: 'bg-danger-container text-on-danger-container border-danger/35',
  FAILED: 'bg-danger-container text-on-danger-container border-danger/35',

  PLATFORM_ADMIN: 'bg-primary-container text-on-primary-container border-primary/40',

  CANCELLED: 'bg-muted-container text-on-muted-container border-white/10',
  booked: 'bg-muted-container text-on-muted-container border-white/10',
};

export default function StatusBadge({ value }) {
  const style = BADGE_STYLES[value] || 'bg-white/[0.06] text-on-surface-variant border-white/10';

  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-full border backdrop-blur-sm px-2.5 py-0.5 font-label text-label-sm uppercase tracking-wider ${style}`}
    >
      {value}
    </span>
  );
}
