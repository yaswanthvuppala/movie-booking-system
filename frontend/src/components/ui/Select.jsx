import { useEffect, useRef, useState } from 'react';

export default function Select({
  value,
  onChange,
  options = [],
  label = '',
  icon = '',
  ariaLabel = '',
  placeholder = 'Select an option',
  variant = 'field',
  align = 'left',
  placement = 'bottom',
  disabled = false,
  className = '',
}) {
  const [open, setOpen] = useState(false);
  const containerRef = useRef(null);

  const normalizedOptions = options.map((opt) =>
    typeof opt === 'string' ? { value: opt, label: opt } : opt
  );
  const selectedOption = normalizedOptions.find((o) => o.value === value) || null;

  useEffect(() => {
    if (!open) return undefined;

    function handleOutsideClick(e) {
      if (containerRef.current && !containerRef.current.contains(e.target)) {
        setOpen(false);
      }
    }
    function handleKeyDown(e) {
      if (e.key === 'Escape') {
        setOpen(false);
      }
    }

    document.addEventListener('mousedown', handleOutsideClick);
    window.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('mousedown', handleOutsideClick);
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [open]);

  function handleSelect(nextVal) {
    onChange?.(nextVal);
    setOpen(false);
  }

  function handleTriggerKeyDown(e) {
    if (disabled) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      if (!open) {
        setOpen(true);
        return;
      }
      if (normalizedOptions.length === 0) return;
      const idx = normalizedOptions.findIndex((o) => o.value === value);
      const delta = e.key === 'ArrowDown' ? 1 : -1;
      const nextIdx = (idx + delta + normalizedOptions.length) % normalizedOptions.length;
      onChange?.(normalizedOptions[nextIdx].value);
    } else if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      setOpen((prev) => !prev);
    }
  }

  const isPill = variant === 'pill';

  const triggerClass = isPill
    ? `inline-flex items-center justify-between gap-2 rounded-full bg-white/[0.05] hover:bg-white/[0.1] border ${
        open ? 'border-primary/60 ring-2 ring-primary/25 bg-white/[0.09]' : 'border-white/12 hover:border-white/20'
      } pl-3 pr-2.5 py-1.5 text-label-md font-label text-on-surface transition-all duration-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-cyan/60`
    : `w-full inline-flex items-center justify-between gap-2 rounded bg-bg-secondary/85 hover:bg-bg-secondary border ${
        open ? 'border-primary ring-2 ring-primary/25' : 'border-white/10 hover:border-white/20'
      } px-3.5 py-2.5 text-body-md text-on-surface transition-all duration-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/50`;

  const menuAlignClass = align === 'right' ? 'right-0' : 'left-0';
  const menuPlacementClass = placement === 'top' ? 'bottom-full mb-2' : 'top-full mt-2';

  return (
    <div ref={containerRef} className={`relative flex flex-col gap-1.5 ${className}`}>
      {label && <span className="font-label text-label-md text-on-surface">{label}</span>}

      <button
        type="button"
        disabled={disabled}
        aria-label={ariaLabel || label || placeholder}
        aria-haspopup="listbox"
        aria-expanded={open}
        onClick={() => !disabled && setOpen((prev) => !prev)}
        onKeyDown={handleTriggerKeyDown}
        className={`${triggerClass} ${disabled ? 'opacity-50 cursor-not-allowed' : 'cursor-pointer'}`}
      >
        <span className="flex items-center gap-2 min-w-0 truncate">
          {icon && (
            <span className="material-symbols-outlined text-[16px] text-cyan shrink-0" aria-hidden="true">
              {icon}
            </span>
          )}
          <span className={`truncate ${selectedOption ? 'text-on-surface' : 'text-on-surface-variant'}`}>
            {selectedOption ? selectedOption.label : placeholder}
          </span>
        </span>

        <span
          aria-hidden="true"
          className={`material-symbols-outlined text-[18px] text-on-surface-variant transition-transform duration-150 shrink-0 ${
            open ? 'rotate-180 text-primary-soft' : ''
          }`}
        >
          expand_more
        </span>
      </button>

      {open && (
        <ul
          role="listbox"
          aria-label={ariaLabel || label || 'Options'}
          className={`absolute ${menuPlacementClass} ${menuAlignClass} z-50 min-w-full w-max max-w-[280px] max-h-64 overflow-y-auto rounded-md bg-bg-secondary backdrop-blur-2xl border border-white/15 p-1.5 shadow-glass flex flex-col gap-0.5`}
        >
          {normalizedOptions.length === 0 ? (
            <li className="px-3 py-2 font-body text-body-sm text-on-surface-variant">No options available</li>
          ) : (
            normalizedOptions.map((opt) => {
              const isSelected = opt.value === value;
              return (
                <li
                  key={opt.value}
                  role="option"
                  aria-selected={isSelected}
                  onClick={() => handleSelect(opt.value)}
                  className={`flex items-center justify-between gap-3 px-3 py-2 rounded-sm cursor-pointer font-label text-label-md transition-all duration-state-change ${
                    isSelected
                      ? 'bg-primary-container border border-primary/40 text-on-surface'
                      : 'text-on-surface-variant hover:text-on-surface hover:bg-white/[0.08] border border-transparent'
                  }`}
                >
                  <span className="truncate">{opt.label}</span>
                  {isSelected && (
                    <span className="material-symbols-outlined text-[16px] text-cyan shrink-0" aria-hidden="true">
                      check
                    </span>
                  )}
                </li>
              );
            })
          )}
        </ul>
      )}
    </div>
  );
}
