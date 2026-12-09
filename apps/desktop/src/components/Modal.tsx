// A modal dialog (DESIGN.md modal): the dialog itself takes the focus when
// it opens, never one of its buttons (E04-REQ-44); Tab stays inside it;
// Escape calls onEscape; the focus goes back where it was when it closes.
// The window holds one modal state, so a second dialog never opens over it.
import { useEffect, useRef, type ReactNode } from 'react';

const focusable =
  'button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])';

/** The stops of Tab in the dialog: one per radio group (its checked radio, else its first), as a browser does. */
export function tabStops(root: HTMLElement): HTMLElement[] {
  const all = Array.from(root.querySelectorAll<HTMLElement>(focusable));
  const stops: HTMLElement[] = [];
  const groups = new Set<string>();
  for (const el of all) {
    if (el instanceof HTMLInputElement && el.type === 'radio' && el.name !== '') {
      if (groups.has(el.name)) continue;
      groups.add(el.name);
      const group = all.filter((x): x is HTMLInputElement => x instanceof HTMLInputElement && x.type === 'radio' && x.name === el.name);
      stops.push(group.find((r) => r.checked) ?? el);
    } else {
      stops.push(el);
    }
  }
  return stops;
}

function stopOf(stops: readonly HTMLElement[], active: Element | null): number {
  const i = stops.indexOf(active as HTMLElement);
  if (i >= 0 || !(active instanceof HTMLInputElement) || active.type !== 'radio') return i;
  return stops.findIndex((s) => s instanceof HTMLInputElement && s.type === 'radio' && s.name === active.name);
}

/** Where the focus goes when the element that opened the dialog is gone: the title of the view. */
function focusViewTitle(): void {
  document.querySelector<HTMLElement>('[data-view-title]')?.focus();
}

export function Modal({
  labelledBy,
  describedBy,
  onEscape,
  children,
  testId,
  live,
}: {
  labelledBy: string;
  /** The id of the text that explains the dialog. */
  describedBy?: string;
  onEscape: () => void;
  children: ReactNode;
  testId?: string;
  /**
   * What the window announces while the dialog is open (the toasts): the
   * rest of the window is hidden from assistive technologies by aria-modal.
   */
  live?: string;
}) {
  const dialog = useRef<HTMLDivElement>(null);
  const escape = useRef(onEscape);
  useEffect(() => {
    escape.current = onEscape;
  }, [onEscape]);

  useEffect(() => {
    const origin = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    dialog.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      const root = dialog.current;
      if (!root) return;
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        escape.current();
        return;
      }
      if (e.key !== 'Tab') return;
      e.preventDefault();
      const stops = tabStops(root);
      if (stops.length === 0) {
        root.focus();
        return;
      }
      const i = stopOf(stops, document.activeElement);
      const next = i < 0 ? (e.shiftKey ? stops.length - 1 : 0) : (i + (e.shiftKey ? -1 : 1) + stops.length) % stops.length;
      stops[next]?.focus();
    };
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('keydown', onKey);
      if (origin?.isConnected) origin.focus();
      else focusViewTitle();
    };
  }, []);

  return (
    <div className="modal-backdrop">
      <div
        ref={dialog}
        className="modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby={labelledBy}
        aria-describedby={describedBy}
        tabIndex={-1}
        data-testid={testId}
      >
        {children}
        <div className="visually-hidden" role="status" aria-live="polite" data-testid="modal-live">
          {live ?? ''}
        </div>
      </div>
    </div>
  );
}
