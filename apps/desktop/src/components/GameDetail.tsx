// Going back in a save (ECR-17): the history of each Save of a game as the local API gives it (INV-8, INV-16): the Head is marked "Current version", the Versions not taken in a
// Conflict decided here come first, and any other Version can be restored.
import { useEffect, useRef, useState } from 'react';
import type { HistoryEntry, HistoryResult } from '../api/client';
import { errorCode } from '../hooks/useDaemon';
import type { Translate } from '../i18n';
import { buildCards, historyRows, saveKeyId } from '../model/conflicts';
import { pillOf, type GameRow, type RowSave } from '../model/games';
import { historyItems, notTakenFor, restoreBlocked } from '../model/history';
import { StatusPill } from './StatusPill';
import { VersionCard } from './VersionCard';

type Loaded = { ok: true; value: HistoryResult } | { ok: false; code: string };

function historyErrorKey(code: string): string {
  if (code === 'service_unreachable') return 'desktop.history.offline';
  if (code === 'unknown_save') return 'desktop.history.empty';
  return 'desktop.history.error';
}

function SaveHistory({
  save,
  loaded,
  t,
  lang,
  names,
  onRestore,
}: {
  save: RowSave;
  loaded: Loaded | undefined;
  t: Translate;
  lang: string;
  names: ReadonlyMap<string, string>;
  onRestore: (save: RowSave, entry: HistoryEntry) => void;
}) {
  if (loaded === undefined) {
    return (
      <p className="history__message" role="status">
        {t('desktop.history.loading')}
      </p>
    );
  }
  if (!loaded.ok) {
    return (
      <p className="history__message" data-testid="history-error">
        {t(historyErrorKey(loaded.code))}
      </p>
    );
  }
  const versions = loaded.value.versions;
  const items = historyItems(versions, notTakenFor(save.key));
  if (items.length === 0) {
    return (
      <p className="history__message" data-testid="history-empty">
        {t('desktop.history.empty')}
      </p>
    );
  }
  const blocked = restoreBlocked(versions);
  return (
    <>
      {blocked ? <p className="history__note">{t('desktop.history.conflict_first')}</p> : null}
      <ul className="history__list">
        {items.map(({ entry, notTaken }) => {
          const [card] = buildCards([entry], { t, lang, names }, historyRows, false);
          if (!card) return null;
          const tag = entry.head ? t('desktop.history.current') : notTaken ? t('desktop.history.not_taken') : undefined;
          return (
            <li key={entry.version_id} data-testid="history-item" data-version={entry.version_id} data-head={entry.head ? 'true' : undefined}>
              <VersionCard
                card={card}
                t={t}
                tag={tag}
                action={
                  entry.head ? null : (
                    <button
                      type="button"
                      className="button button--secondary"
                      disabled={blocked}
                      onClick={() => onRestore(save, entry)}
                    >
                      {t('conflict.continue')}
                    </button>
                  )
                }
              />
            </li>
          );
        })}
      </ul>
    </>
  );
}

export function GameDetail({
  row,
  t,
  lang,
  names,
  reload,
  history,
  onRestore,
  held,
}: {
  row: GameRow;
  t: Translate;
  lang: string;
  names: ReadonlyMap<string, string>;
  /** Changes when the history must be read again (after a restoration). */
  reload: number;
  history: (adapter: string, titleId: string) => Promise<HistoryResult>;
  onRestore: (save: RowSave, entry: HistoryEntry) => void;
  /** The name of the save whose versions these are: the one this device holds. */
  held?: string;
}) {
  // The last answer of each Save stays shown until the next one arrives: a
  // read after a restoration never replaces the list by "Loading", so the
  // focus does not fall out of the page.
  const [loaded, setLoaded] = useState<Readonly<Record<string, Loaded>>>({});
  const savesKey = JSON.stringify(row.saves);
  const title = useRef<HTMLHeadingElement>(null);

  // A Version restored becomes the Head and loses its button, so
  // the focus, fallen on the page, goes to the title of the view.
  useEffect(() => {
    const active = document.activeElement;
    if (active === null || active === document.body) title.current?.focus();
  }, [loaded]);

  // One GET /v1/history per Save, when this opens and after a restoration.
  useEffect(() => {
    let live = true;
    const saves = JSON.parse(savesKey) as RowSave[];
    for (const save of saves) {
      const id = saveKeyId(save.key);
      history(save.adapter, save.key.title_id).then(
        (value) => {
          if (live) setLoaded((l) => ({ ...l, [id]: { ok: true, value } }));
        },
        (err: unknown) => {
          const code = errorCode(err);
          if (live) setLoaded((l) => ({ ...l, [id]: { ok: false, code } }));
        },
      );
    }
    return () => {
      live = false;
    };
  }, [savesKey, reload, history]);

  const pill = pillOf(row);
  return (
    <section className="game-detail" aria-labelledby="game-detail-title" data-testid="game-detail">
      <h2 id="game-detail-title" tabIndex={-1} ref={title} data-view-title>
        {row.name}
      </h2>
      {row.state === 'up_to_date' ? null : (
        <p className="game-detail__meta">
          <StatusPill icon={pill.icon} tone={pill.tone} label={t(pill.labelKey)} />
        </p>
      )}
      <h3>{held === undefined ? t('desktop.history.title') : t('desktop.history.of', { name: held })}</h3>
      <p className="game-detail__meta">{row.emulators.join(', ')}</p>
      {row.saves.map((save) => (
        <div key={saveKeyId(save.key)} className="history" data-testid="history">
          <SaveHistory
            save={save}
            loaded={loaded[saveKeyId(save.key)]}
            t={t}
            lang={lang}
            names={names}
            onRestore={onRestore}
          />
        </div>
      ))}
    </section>
  );
}
