const GRADIENTS = [
  'from-rose-950 via-slate-900 to-indigo-950',
  'from-amber-950 via-slate-900 to-rose-950',
  'from-emerald-950 via-slate-900 to-cyan-950',
  'from-violet-950 via-slate-900 to-fuchsia-950',
  'from-sky-950 via-slate-900 to-indigo-950',
];

export default function MoviePoster({ title = 'Movie', language = '' }) {
  // Pick a consistent visual backdrop based on the movie title
  let hash = 0;
  for (let i = 0; i < title.length; i += 1) {
    hash = title.charCodeAt(i) + ((hash << 5) - hash);
  }
  const gradient = GRADIENTS[Math.abs(hash) % GRADIENTS.length];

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
