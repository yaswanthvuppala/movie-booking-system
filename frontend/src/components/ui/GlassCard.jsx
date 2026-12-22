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
    ? 'transition-[transform,background-color,border-color,box-shadow] ease-ios-micro duration-surface-enter hover:border-white/20 hover:bg-surface/80 hover:-translate-y-0.5 active:scale-[0.97]'
    : '';

  return (
    <Component className={`rounded-lg ${surfaceClass} ${interactiveClass} ${className}`} {...props}>
      {children}
    </Component>
  );
}
