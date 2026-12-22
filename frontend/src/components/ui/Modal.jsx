import { useEffect } from 'react';
import { createPortal } from 'react-dom';
import { AnimatePresence, motion } from 'framer-motion';
import { BACKDROP_VARIANTS, MODAL_VARIANTS } from '../../lib/motion';

export default function Modal({ open, onClose, title, subtitle, children, footer, maxWidth = 'max-w-lg' }) {
  useEffect(() => {
    if (!open) return undefined;
    function onKeyDown(e) {
      if (e.key === 'Escape') onClose?.();
    }
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, onClose]);

  return createPortal(
    <AnimatePresence>
      {open && (
        <motion.div
          role="dialog"
          aria-modal="true"
          aria-labelledby="modal-title"
          variants={BACKDROP_VARIANTS}
          initial="initial"
          animate="animate"
          exit="exit"
          className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/65"
          onClick={onClose}
        >
          <motion.div
            variants={MODAL_VARIANTS}
            initial="initial"
            animate="animate"
            exit="exit"
            className={`w-full ${maxWidth} cb-glass-strong rounded-xl p-6 sm:p-7 flex flex-col gap-5 shadow-glass max-h-[90vh] overflow-y-auto`}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start justify-between gap-4 border-b border-white/10 pb-4">
              <div className="flex flex-col gap-1">
                <h2 id="modal-title" className="font-headline text-title-lg text-on-surface">
                  {title}
                </h2>
                {subtitle && <p className="font-body text-body-sm text-on-surface-variant">{subtitle}</p>}
              </div>
              <button
                type="button"
                onClick={onClose}
                aria-label="Close modal"
                className="w-8 h-8 rounded-full bg-white/[0.06] hover:bg-white/[0.12] border border-white/10 text-on-surface-variant hover:text-on-surface flex items-center justify-center transition-[transform,background-color,color] ease-ios-micro duration-state-change active:scale-[0.97] shrink-0"
              >
                <span className="material-symbols-outlined text-[18px]" aria-hidden="true">close</span>
              </button>
            </div>

            <div className="font-body text-body-md text-on-surface-variant">{children}</div>

            {footer && (
              <div className="flex flex-wrap items-center justify-end gap-3 pt-4 border-t border-white/10">
                {footer}
              </div>
            )}
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>,
    document.body
  );
}
