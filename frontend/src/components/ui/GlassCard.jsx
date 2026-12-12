export default function GlassCard({
  children,
  className = '',
  interactive = false,
  strong = false,
  as: Component = 'div',
  ...props
}) {
  const surfaceClass = strong ? 'cb-glass-strong' : 'cb-glass';
  const interactiveClass = interactive
    ? 'transition-all duration-state-change hover:border-white/20 hover:bg-surface/80 hover:-translate-y-0.5'
    : '';

  return (
    <Component className={`rounded-lg ${surfaceClass} ${interactiveClass} ${className}`} {...props}>
      {children}
    </Component>
  );
}
