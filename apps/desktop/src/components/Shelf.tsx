// The games of the player on a shelf (ECR-16), then, under it, the game chosen:
// its saves and "Play" (ECR-17). The last game played is chosen at first. The
// arrows, the wheel, a finger and a gamepad go along the shelf; choosing a game
// or a save changes nothing before "Play".
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from 'react';
import type { LocalApi } from '../api/client';
import type { Translate } from '../i18n';
import { pillOf } from '../model/games';
import { consolesOf, inOrder, lastOne, looks, matches, pictureOf, searchFrom, tallest, type Look, type ShelfGame } from '../model/shelf';
import { Cart } from './Cart';
import { StatusPill } from './StatusPill';

/** The place after the last game: a game that is not there. */
export const missingId = 'missing';

/**
 * The next control in a direction, by where things are on the screen: a row up
 * or down, else the one before or after. Null when there is none that way.
 */
export function towards(root: HTMLElement, from: HTMLElement, key: string): HTMLElement | null {
  const all = [...root.querySelectorAll<HTMLElement>('button, input, select')].filter((el) => el.tabIndex >= 0 && !(el as HTMLButtonElement).disabled);
  const at = all.indexOf(from);
  if (key === 'ArrowLeft') return all[at - 1] ?? null;
  if (key === 'ArrowRight') return all[at + 1] ?? null;
  const here = from.getBoundingClientRect();
  const middle = (r: DOMRect) => r.left + r.width / 2;
  let best: HTMLElement | null = null;
  let least = Infinity;
  for (const el of all) {
    const r = el.getBoundingClientRect();
    const gap = key === 'ArrowDown' ? r.top - here.bottom : here.top - r.bottom;
    if (el === from || gap < -1 || r.height === 0) continue;
    // The nearest row first, then the nearest in it.
    const far = gap * 8 + Math.abs(middle(r) - middle(here));
    if (far < least) [best, least] = [el, far];
  }
  return best;
}

export function Shelf({
  games,
  loading,
  known,
  api,
  t,
  lang,
  title,
  chosen,
  onChoose,
  onLeave,
  look,
  onLook,
  arriving,
  panel,
  missing,
}: {
  /** Every game of the player, sorted by name. */
  games: readonly ShelfGame[];
  loading: boolean;
  /** The saves are known, or never will be: the last game played can be told. */
  known: boolean;
  api: LocalApi;
  t: Translate;
  lang: string;
  /** Whose games they are. */
  title: string;
  /** The game chosen earlier; the last one played when absent. */
  chosen: string | null;
  onChoose: (id: string) => void;
  /** Back from the shelf: who plays. */
  onLeave?: () => void;
  /** Cartridges, or covers. */
  look: Look;
  onLook: (look: Look) => void;
  /** Covers are being downloaded. */
  arriving: boolean;
  /** What shows under the shelf for a game. */
  panel: (game: ShelfGame) => ReactNode;
  /** What to do when a game is not there. */
  missing: ReactNode;
}) {
  const [onlyConsole, setOnlyConsole] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  // Told once, when the shelf opens: a sync never moves the games under the hand.
  const [first, setFirst] = useState<{ id?: string } | null>(null);
  if (first === null && known && !loading) setFirst({ id: lastOne(games) });
  const scroller = useRef<HTMLUListElement>(null);
  const bar = useRef<HTMLDivElement>(null);
  const below = useRef<HTMLDivElement>(null);
  /** A gesture chose a game: only then does the shelf move. */
  const moved = useRef(false);
  /** When the shelf last moved: an arrow that is held leaves it no time to glide. */
  const glided = useRef(-Infinity);
  const [lifted, setLifted] = useState<string | null>(null);

  const ordered = inOrder(games, first?.id, lang);
  const consoles = consolesOf(ordered);
  const severalConsoles = consoles.length > 1;
  // A console whose last game went leaves no empty shelf behind it.
  const filter = consoles.some((c) => c.name === onlyConsole) ? onlyConsole : null;
  const searching = games.length >= searchFrom && query.trim() !== '';
  const shown = ordered.filter((g) => (filter === null || g.console === filter) && (!searching || matches(g.row.name, query)));
  const current = chosen === missingId ? undefined : (shown.find((g) => g.id === chosen) ?? shown[0]);
  const currentId = current?.id ?? missingId;

  // The game chosen stays in the middle of a shelf wider than the window.
  useLayoutEffect(() => {
    const row = scroller.current;
    const el = row?.querySelector<HTMLElement>('[aria-current="true"]')?.closest('li');
    if (!row || !el || typeof row.scrollTo !== 'function') return;
    const now = performance.now();
    const calm = !moved.current || now - glided.current < 300 || window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    glided.current = now;
    row.scrollTo({ left: el.offsetLeft - (row.clientWidth - el.offsetWidth) / 2, behavior: calm ? 'instant' : 'smooth' });
  }, [currentId, filter, query, loading]);

  /** The middle of the game chosen on the screen, before its look changes. */
  const stood = useRef<number | null>(null);
  const middleOfChosen = () => {
    const at = scroller.current?.querySelector('[aria-current="true"]')?.getBoundingClientRect();
    return at ? at.left + at.width / 2 : null;
  };
  useLayoutEffect(() => {
    const now = middleOfChosen();
    if (stood.current !== null && now !== null && scroller.current) scroller.current.scrollLeft += now - stood.current;
    stood.current = null;
  }, [look]);

  // Another console was asked from the shelf: its game takes the focus, and its
  // name shows among the others.
  const refocus = useRef(false);
  useEffect(() => {
    bar.current?.querySelector<HTMLElement>('[aria-pressed="true"]')?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
    if (!refocus.current) return;
    refocus.current = false;
    scroller.current?.querySelector<HTMLElement>('[aria-current="true"]')?.focus({ preventScroll: true });
  }, [filter]);

  // The wheel turns along the shelf and the consoles, and goes on with the page
  // at their ends.
  useEffect(() => {
    const rows: HTMLElement[] = [scroller.current, bar.current].filter((row) => row !== null);
    const onWheel = (e: WheelEvent) => {
      const row = e.currentTarget as HTMLElement;
      if (e.ctrlKey || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return;
      const room = e.deltaY > 0 ? row.scrollWidth - row.clientWidth - row.scrollLeft : row.scrollLeft;
      if (room < 1) return;
      e.preventDefault();
      row.scrollLeft += e.deltaMode === 1 ? e.deltaY * 40 : e.deltaY;
    };
    for (const row of rows) row.addEventListener('wheel', onWheel, { passive: false });
    return () => {
      for (const row of rows) row.removeEventListener('wheel', onWheel);
    };
  }, [loading, severalConsoles]);

  if (loading) {
    return (
      <p className="games__message" role="status">
        {t('desktop.games.loading')}
      </p>
    );
  }

  /** Another part of the shelf: a game of it is chosen again, not its end. */
  const back = () => {
    if (chosen === missingId) onChoose('');
  };
  /** The same shelf, with the other look: the game chosen stays where it is on the screen. */
  const turnTo = (next: Look) => {
    if (next === look) return;
    stood.current = middleOfChosen();
    onLook(next);
  };
  const choose = (id: string, focus = false) => {
    moved.current = true;
    setLifted(id);
    onChoose(id);
    if (focus) scroller.current?.querySelector<HTMLElement>(`[data-game="${CSS.escape(id)}"]`)?.focus({ preventScroll: true });
  };
  const see = (name: string | null) => {
    setOnlyConsole(name);
    setQuery('');
    back();
  };
  /** The console after or before, around; the focus stays on the shelf. */
  const turn = (step: number) => {
    if (!severalConsoles) return;
    const names = [null, ...consoles.map((c) => c.name)];
    refocus.current = true;
    see(names[(names.indexOf(filter) + step + names.length) % names.length] ?? null);
  };
  const toPanel = () => {
    const target = below.current?.querySelector<HTMLElement>('[data-play]') ?? below.current?.querySelector<HTMLElement>('[aria-pressed="true"]') ?? below.current?.querySelector<HTMLElement>('button, select');
    target?.focus();
    return target != null;
  };
  const toShelf = () => scroller.current?.querySelector<HTMLElement>('[aria-current="true"]')?.focus();

  const ids = [...shown.map((g) => g.id), missingId];
  const onShelfKey = (e: KeyboardEvent) => {
    const at = ids.indexOf(currentId);
    const to =
      e.key === 'ArrowRight' ? at + 1 : e.key === 'ArrowLeft' ? at - 1 : e.key === 'Home' ? 0 : e.key === 'End' ? ids.length - 1 : null;
    if (to !== null) {
      e.preventDefault();
      const id = ids[to];
      if (id !== undefined) choose(id, true);
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      toPanel();
    } else if (e.key === 'ArrowUp') {
      const up = document.querySelector<HTMLElement>('.shelf__bar [aria-pressed="true"], .shelf__bar input');
      if (!up) return;
      e.preventDefault();
      up.focus();
    }
  };

  return (
    <section
      className="shelf"
      aria-label={title}
      data-testid="shelf"
      // The room for the tallest of them, so that the plank never moves.
      style={{ '--tall': tallest(games) } as CSSProperties}
      onKeyDown={(e) => {
        if (e.defaultPrevented) return;
        if (e.key === 'PageDown' || e.key === 'PageUp') {
          e.preventDefault();
          turn(e.key === 'PageDown' ? 1 : -1);
          return;
        }
        if (e.key.toLowerCase() === 'v' && !e.ctrlKey && !e.metaKey && !e.altKey && !(e.target instanceof HTMLInputElement) && !(e.target instanceof HTMLSelectElement)) {
          e.preventDefault();
          turnTo(look === 'carts' ? 'covers' : 'carts');
          return;
        }
        if (e.key !== 'Escape') return;
        e.preventDefault();
        if (scroller.current?.contains(document.activeElement)) onLeave?.();
        else toShelf();
      }}
    >
      <h2 className="visually-hidden">{title}</h2>
      <div
        className="shelf__bar"
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown') {
            e.preventDefault();
            toShelf();
            return;
          }
          if ((e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') || e.target instanceof HTMLInputElement) return;
          e.preventDefault();
          towards(e.currentTarget, e.target as HTMLElement, e.key)?.focus();
        }}
      >
        {severalConsoles ? (
          <div className="consoles" ref={bar} role="group" aria-label={t('desktop.shelf.consoles')}>
            {[null, ...consoles].map((c) => (
              <button
                key={c?.name ?? ''}
                type="button"
                className="consoles__one"
                aria-pressed={filter === (c?.name ?? null)}
                aria-label={c?.name}
                onClick={() => see(c?.name ?? null)}
              >
                {c?.short ?? t('desktop.shelf.all')}
              </button>
            ))}
          </div>
        ) : null}
        <div className="looks" role="group" aria-label={t('desktop.shelf.look')}>
          {looks.map((l) => (
            <button
              key={l}
              type="button"
              className="looks__one"
              aria-pressed={look === l}
              aria-keyshortcuts="V"
              title={`${t(l === 'carts' ? 'desktop.shelf.look_carts' : 'desktop.shelf.look_covers')} (V)`}
              onClick={() => turnTo(l)}
            >
              {t(l === 'carts' ? 'desktop.shelf.look_carts' : 'desktop.shelf.look_covers')}
            </button>
          ))}
        </div>
        {games.length >= searchFrom ? (
          <input
            type="text"
            className="shelf__search"
            aria-label={t('desktop.shelf.search')}
            placeholder={t('desktop.shelf.search')}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              back();
            }}
            autoComplete="off"
            spellCheck={false}
          />
        ) : null}
      </div>
      <ul className="shelf__row" ref={scroller} aria-label={title} onKeyDown={onShelfKey}>
        {shown.map((g, i) => {
          const pill = pillOf(g.row);
          const on = g.id === currentId;
          const picture = pictureOf(g.game, look);
          const coming = arriving && picture.coming === true;
          const body = (
            <>
              <Cart key={look} id={g.id} name={g.row.name} shape={g.shape} box={g.box} {...picture} coming={coming} api={api} />
              {g.row.state === 'up_to_date' ? null : <StatusPill icon={pill.icon} tone={pill.tone} label={t(pill.labelKey)} />}
            </>
          );
          const before = shown[i - 1];
          return (
            <li
              key={g.id}
              className={before && before.console !== g.console ? 'shelf__game shelf__game--next' : 'shelf__game'}
              data-testid="game-row"
              data-state={g.row.state}
              data-removed={g.row.removed || undefined}
            >
              {/* A game stands alone for a screen reader: its name, its console, its state. */}
              <button
                type="button"
                className={lifted === g.id ? 'shelf__cart shelf__cart--lifted' : 'shelf__cart'}
                data-game={g.id}
                tabIndex={on ? 0 : -1}
                aria-current={on || undefined}
                aria-labelledby={`game-${i}`}
                aria-describedby={`game-${i}-details`}
                onClick={() => {
                  // Once more on the game chosen: on to "Play".
                  if (on) toPanel();
                  else choose(g.id);
                }}
              >
                {body}
              </button>
              <span className="visually-hidden" id={`game-${i}`}>
                {g.row.name}
              </span>
              <span className="visually-hidden" id={`game-${i}-details`}>
                {[g.row.keyless ? null : g.console, t(pill.labelKey), g.game ? t('desktop.games.saves', { n: g.game.playthroughs.length }) : null, coming ? t('desktop.covers.loading') : null]
                  .filter((part) => part !== null)
                  .join(', ')}
              </span>
            </li>
          );
        })}
        <li className="shelf__game">
          <button
            type="button"
            className={lifted === missingId ? 'shelf__cart shelf__cart--lifted' : 'shelf__cart'}
            data-game={missingId}
            tabIndex={currentId === missingId ? 0 : -1}
            aria-current={currentId === missingId || undefined}
            aria-label={t('desktop.games.missing')}
            title={t('desktop.games.missing')}
            onClick={() => choose(missingId)}
          >
            <Cart id={missingId} name="" shape="none" api={api} />
          </button>
        </li>
      </ul>
      <div
        className="shelf__below"
        ref={below}
        onKeyDown={(e) => {
          if (!e.key.startsWith('Arrow') || e.defaultPrevented || e.target instanceof HTMLInputElement || e.target instanceof HTMLSelectElement) return;
          e.preventDefault();
          const next = towards(e.currentTarget, e.target as HTMLElement, e.key);
          if (next) next.focus();
          else if (e.key === 'ArrowUp') toShelf();
        }}
      >
        {current ? (
          panel(current)
        ) : (
          <div className="shelf__missing">
            {games.length === 0 ? (
              <p className="games__message" data-testid="games-empty">
                {t('desktop.games.empty')}
              </p>
            ) : shown.length === 0 ? (
              <p className="shelf__none" role="status">
                {t('desktop.shelf.none', { name: query.trim() })}
              </p>
            ) : null}
            <h3>{t('desktop.games.missing')}</h3>
            {missing}
          </div>
        )}
      </div>
    </section>
  );
}
