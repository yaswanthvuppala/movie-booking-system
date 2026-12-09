import { useEffect, useState } from 'react';

const GRADIENTS = [
  'from-rose-950 via-slate-900 to-indigo-950',
  'from-amber-950 via-slate-900 to-rose-950',
  'from-emerald-950 via-slate-900 to-cyan-950',
  'from-violet-950 via-slate-900 to-fuchsia-950',
  'from-sky-950 via-slate-900 to-indigo-950',
];

export default function MoviePoster({ title = 'Movie', language = '', posterUrl = '', compact = false }) {
  const [imgError, setImgError] = useState(false);

  useEffect(() => {
    setImgError(false);
  }, [posterUrl]);

  const trimmedUrl = posterUrl?.trim();

  if (trimmedUrl && !imgError) {
    return (
      <div className="relative w-full h-full bg-surface-container-low overflow-hidden select-none">
        <img
          src={trimmedUrl}
          alt={`${title} poster`}
          onError={() => setImgError(true)}
          className="w-full h-full object-cover"
        />
        {!compact && language && (
          <span className="absolute top-3 right-3 rounded-full bg-surface/80 backdrop-blur-sm border border-outline-variant px-2.5 py-0.5 font-label text-label-sm text-on-surface">
            {language}
          </span>
        )}
      </div>
    );
  }

  // Pick a consistent fallback backdrop based on the movie title
  let hash = 0;
  for (let i = 0; i < title.length; i += 1) {
    hash = title.charCodeAt(i) + ((hash << 5) - hash);
  }
  const gradient = GRADIENTS[Math.abs(hash) % GRADIENTS.length];

  if (compact) {
    return (
      <div className={`w-full h-full bg-gradient-to-br ${gradient} flex items-center justify-center select-none`}>
        <span className="material-symbols-outlined text-title-md text-primary" aria-hidden="true">movie</span>
      </div>
    );
  }

  return (
    <div className={`w-full h-full bg-gradient-to-br ${gradient} p-4 flex flex-col justify-between select-none`}>
      <div className="flex items-center justify-between">
        <span className="w-8 h-8 rounded bg-surface/60 border border-outline-variant flex items-center justify-center text-primary">
          <span className="material-symbols-outlined text-title-md" aria-hidden="true">movie</span>
        </span>
        {language && (
          <span className="rounded-full bg-surface/75 border border-outline-variant px-2.5 py-0.5 font-label text-label-sm text-on-surface">
            {language}
          </span>
        )}
      </div>

      <div>
        <p className="font-headline text-title-lg text-on-surface line-clamp-3 leading-snug">
          {title}
        </p>
      </div>
    </div>
  );
}
