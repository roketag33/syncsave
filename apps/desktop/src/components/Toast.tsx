// Toasts (DESIGN.md toast): short, never the only carrier of a failure
// (E04-REQ-14): each one points to its entry in Problems.
import type { Translate } from '../i18n';
import type { Toast } from '../hooks/useDaemon';

export function Toasts({ toasts, t, onDismiss }: { toasts: readonly Toast[]; t: Translate; onDismiss: (id: number) => void }) {
  return (
    <div className="toasts" role="status" aria-live="polite">
      {toasts.map((toast) => (
        <div key={toast.id} className="toast" data-testid="toast" data-problem={toast.problemId}>
          <span>{t(toast.messageKey)}</span>
          <button type="button" className="button button--ghost" onClick={() => onDismiss(toast.id)}>
            {t('desktop.action.dismiss')}
          </button>
        </div>
      ))}
    </div>
  );
}
