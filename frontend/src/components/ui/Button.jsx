const VARIANTS = {
  primary:
    'bg-primary hover:bg-primary-hover text-on-primary shadow-violet-glow border border-primary-soft/25 focus-visible:ring-2 focus-visible:ring-cyan/60',
  secondary:
    'bg-white/[0.06] hover:bg-white/[0.11] text-on-surface border border-white/15 hover:border-white/25 focus-visible:ring-2 focus-visible:ring-primary/50',
  ghost:
    'bg-transparent hover:bg-white/[0.06] text-on-surface-variant hover:text-on-surface border border-transparent focus-visible:ring-2 focus-visible:ring-primary/50',
  danger:
    'bg-danger-container hover:bg-danger/25 text-on-danger-container border border-danger/35 focus-visible:ring-2 focus-visible:ring-danger/60',
  success:
    'bg-success-container hover:bg-success/25 text-on-success-container border border-success/35 focus-visible:ring-2 focus-visible:ring-success/60',
};

const SIZES = {
  sm: 'px-3.5 py-1.5 text-label-md rounded-sm',
  md: 'px-5 py-2.5 text-label-lg rounded',
  lg: 'px-6 py-3 text-label-lg rounded',
};

export default function Button({
  children,
  variant = 'primary',
  size = 'md',
  loading = false,
  disabled = false,
  as: Component = 'button',
  className = '',
  type = 'button',
  ...props
}) {
  const isButton = Component === 'button';
  const resolvedProps = isButton ? { type, disabled: disabled || loading } : {};

  return (
    <Component
      {...resolvedProps}
      {...props}
      className={`inline-flex items-center justify-center gap-2 font-label transition-[transform,background-color,border-color,box-shadow,opacity] ease-ios-micro duration-state-change active:scale-[0.97] disabled:active:scale-100 focus-visible:outline-none disabled:opacity-50 disabled:cursor-not-allowed disabled:shadow-none ${
        VARIANTS[variant] || VARIANTS.primary
      } ${SIZES[size] || SIZES.md} ${className}`}
    >
      {loading && (
        <span
          aria-hidden="true"
          className="w-4 h-4 rounded-full border-2 border-current border-t-transparent animate-spin"
        />
      )}
      {children}
    </Component>
  );
}
