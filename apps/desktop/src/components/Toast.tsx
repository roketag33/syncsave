// Toasts (DESIGN.md toast): short. A failure is never carried by a toast
// alone (E04-REQ-14): its toast points to its entry in Problems. An
// information (a new Conflict, a choice applied) has no entry and is not
// shown as an error.
import type { Args, Translate } from '../i18n';
import type { Toast, ToastArg } from '../hooks/useDaemon';

function resolveArgs(args: Readonly<Record<string, ToastArg>> | undefined, t: Translate): Args | undefined {
  if (!args) return undefined;
  const out: Record<string, string | number> = {};
  for (const [name, value] of Object.entries(args)) out[name] = typeof value === 'object' ? t(value.key, value.args) : value;
  return out;
}

/** The text of a toast in the language of the window. */
export function toastText(toast: Toast, t: Translate): string {
  return t(toast.messageKey, resolveArgs(toast.args, t));
}

function toneClass(toast: Toast): string {
  if (toast.problemId) return 'toast toast--error';
  return toast.tone === 'attention' ? 'toast toast--attention' : 'toast toast--info';
}

export function Toasts({ toasts, t, onDismiss }: { toasts: readonly Toast[]; t: Translate; onDismiss: (id: number) => void }) {
  return (
    <div className="toasts" role="status" aria-live="polite">
      {toasts.map((toast) => (
        <div
          key={toast.id}
          className={toneClass(toast)}
          data-testid="toast"
          data-message={toast.messageKey}
          data-problem={toast.problemId}
        >
          <span>{toastText(toast, t)}</span>
          <button type="button" className="button button--ghost" onClick={() => onDismiss(toast.id)}>
            {t('desktop.action.dismiss')}
          </button>
        </div>
      ))}
    </div>
  );
}
