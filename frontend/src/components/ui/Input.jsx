import { useState } from 'react';

export default function Input({
  label,
  icon,
  type = 'text',
  error = '',
  hint = '',
  className = '',
  inputClassName = '',
  allowTogglePassword = false,
  ...props
}) {
  const [showPassword, setShowPassword] = useState(false);
  const isPassword = type === 'password' && allowTogglePassword;
  const resolvedType = isPassword ? (showPassword ? 'text' : 'password') : type;

  return (
    <label className={`flex flex-col gap-1.5 ${className}`}>
      {label && <span className="font-label text-label-md text-on-surface">{label}</span>}
      <div className="relative flex items-center">
        {icon && (
          <span
            aria-hidden="true"
            className="material-symbols-outlined text-[18px] text-on-surface-variant absolute left-3.5 pointer-events-none"
          >
            {icon}
          </span>
        )}
        <input
          type={resolvedType}
          {...props}
          className={`cb-input ${icon ? 'pl-10' : ''} ${isPassword ? 'pr-11' : ''} ${
            error ? 'border-danger/60 focus:border-danger focus:ring-danger/25' : ''
          } ${inputClassName}`}
        />
        {isPassword && (
          <button
            type="button"
            onClick={() => setShowPassword((prev) => !prev)}
            aria-label={showPassword ? 'Hide password' : 'Show password'}
            className="absolute right-2.5 p-1.5 rounded-sm text-on-surface-variant hover:text-on-surface hover:bg-white/[0.06] transition-[transform,background-color,color] ease-ios-micro duration-state-change active:scale-[0.97]"
          >
            <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
              {showPassword ? 'visibility_off' : 'visibility'}
            </span>
          </button>
        )}
      </div>
      {error ? (
        <span className="font-body text-body-sm text-on-danger-container">{error}</span>
      ) : hint ? (
        <span className="font-body text-body-sm text-on-surface-variant">{hint}</span>
      ) : null}
    </label>
  );
}
