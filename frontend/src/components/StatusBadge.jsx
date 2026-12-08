const BADGE_STYLES = {
  // Green / Emerald states
  ACTIVE: 'bg-success-container text-on-success-container border-success/30',
  CONFIRMED: 'bg-success-container text-on-success-container border-success/30',
  available: 'bg-success-container text-on-success-container border-success/30',
  CUSTOMER: 'bg-success-container text-on-success-container border-success/30',

  // Amber / Warning states
  PENDING: 'bg-warning-container text-on-warning-container border-warning/30',
  PENDING_APPROVAL: 'bg-warning-container text-on-warning-container border-warning/30',
  held: 'bg-warning-container text-on-warning-container border-warning/30',
  PARTNER: 'bg-warning-container text-on-warning-container border-warning/30',

  // Red / Danger states
  EXPIRED: 'bg-danger-container text-on-danger-container border-danger/30',
  SUSPENDED: 'bg-danger-container text-on-danger-container border-danger/30',
  FAILED: 'bg-danger-container text-on-danger-container border-danger/30',

  // Primary / Admin badge
  PLATFORM_ADMIN: 'bg-primary-container text-on-primary-container border-primary/40',

  // Muted states
  CANCELLED: 'bg-muted-container text-on-muted-container border-outline-variant',
  booked: 'bg-muted-container text-on-muted-container border-outline-variant',
};

export default function StatusBadge({ value }) {
  const style = BADGE_STYLES[value] || 'bg-surface-container-high text-on-surface-variant border-outline-variant';

  return (
    <span className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-label text-label-sm uppercase ${style}`}>
      {value}
    </span>
  );
}
