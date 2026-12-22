import { useEffect, useState } from 'react';

const GRADIENTS = [
  'from-violet-950 via-[#10121B] to-cyan-950',
  'from-indigo-950 via-[#10121B] to-purple-950',
  'from-slate-900 via-[#10121B] to-violet-950',
  'from-fuchsia-950 via-[#10121B] to-slate-900',
  'from-cyan-950 via-[#10121B] to-indigo-950',
];

export default function MoviePoster({ title = 'Movie', language = '', posterUrl = '', compact = false }) {
  const [imgError, setImgError] = useState(false);

  useEffect(() => {
    setImgError(false);
  }, [posterUrl]);

  const trimmedUrl = posterUrl?.trim();

  if (trimmedUrl && !imgError) {
    return (
      <div className="relative w-full h-full bg-bg-secondary overflow-hidden select-none">
        <img
          src={trimmedUrl}
          alt={`${title} poster`}
          loading="lazy"
          onError={() => setImgError(true)}
          className="w-full h-full object-cover transition-transform ease-ios-sheet duration-500 group-hover:scale-105"
        />
        <div className="absolute inset-0 bg-gradient-to-t from-bg-primary/70 via-transparent to-transparent pointer-events-none" />
        {!compact && language && (
          <span className="absolute top-3 right-3 rounded-full bg-bg-secondary/75 backdrop-blur-lg backdrop-saturate-150 border border-white/15 px-2.5 py-0.5 font-label text-label-sm text-on-surface">
            {language}
          </span>
        )}
      </div>
    );
  }

  let hash = 0;
  for (let i = 0; i < title.length; i += 1) {
    hash = title.charCodeAt(i) + ((hash << 5) - hash);
  }
  const gradient = GRADIENTS[Math.abs(hash) % GRADIENTS.length];

  if (compact) {
    return (
      <div className={`w-full h-full bg-gradient-to-br ${gradient} flex items-center justify-center select-none`}>
        <span className="material-symbols-outlined text-title-md text-primary-soft" aria-hidden="true">
          movie
        </span>
      </div>
    );
  }

  return (
    <div className={`w-full h-full bg-gradient-to-br ${gradient} p-4 flex flex-col justify-between select-none`}>
      <div className="flex items-center justify-between">
        <span className="w-8 h-8 rounded-sm bg-white/[0.08] border border-white/15 backdrop-blur-md flex items-center justify-center text-cyan">
          <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
            movie
          </span>
        </span>
        {language && (
          <span className="rounded-full bg-bg-secondary/75 backdrop-blur-md border border-white/15 px-2.5 py-0.5 font-label text-label-sm text-on-surface">
            {language}
          </span>
        )}
      </div>

      <div>
        <p className="font-headline text-title-lg text-on-surface line-clamp-3 leading-snug">{title}</p>
      </div>
    </div>
  );
}
