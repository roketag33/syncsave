// A version card (DESIGN.md version-card, EXPERIENCE "version card"): where
// the Version comes from and the lines the player compares, a written
// "differs" marker, and no badge that would recommend one (INV-4, INV-5).
// In a Conflict the card is a label around its radio; in the history it is
// a plain block with its own action.
import { useId, type KeyboardEvent, type ReactNode } from 'react';
import type { Translate } from '../i18n';
import type { Card, CardRow } from '../model/conflicts';

export interface CardRadio {
  name: string;
  checked: boolean;
  /** While a choice is being applied, the selection cannot change. */
  disabled?: boolean;
  onChange: () => void;
  onKeyDown: (e: KeyboardEvent<HTMLInputElement>) => void;
}

export function VersionCard({
  card,
  t,
  radio,
  tag,
  action,
}: {
  card: Card;
  t: Translate;
  radio?: CardRadio;
  /** A state of the Version in the history ("Current version", "Not taken"). */
  tag?: string;
  action?: ReactNode;
}) {
  const id = useId();
  const originId = `${id}-origin`;
  const rowsId = `${id}-rows`;
  const value = (row: CardRow) => (
    <span className={row.known ? 'version-card__value' : 'version-card__value version-card__unknown'}>
      {row.value}
      {row.warning ? <span className="version-card__warning">{row.warning}</span> : null}
      {row.differs ? <span className="version-card__differs">{t('desktop.card.differs')}</span> : null}
    </span>
  );
  const body = (
    <>
      <span className="version-card__head">
        <span className="version-card__origin" id={originId}>
          {card.origin}
        </span>
        {tag ? <span className="version-card__tag">{tag}</span> : null}
      </span>
      {radio ? (
        // Inside a label only phrasing content is allowed: spans, no list.
        <span className="version-card__rows" id={rowsId}>
          {card.rows.map((row) => (
            <span key={row.id} className="version-card__row" data-row={row.id} data-differs={row.differs ? 'true' : undefined}>
              <span className="visually-hidden">{`${t(row.labelKey)} `}</span>
              {value(row)}
            </span>
          ))}
        </span>
      ) : (
        <dl className="version-card__rows" id={rowsId}>
          {card.rows.map((row) => (
            <div key={row.id} className="version-card__row" data-row={row.id} data-differs={row.differs ? 'true' : undefined}>
              <dt className="visually-hidden">{t(row.labelKey)}</dt>
              <dd>{value(row)}</dd>
            </div>
          ))}
        </dl>
      )}
      {action ? <span className="version-card__action">{action}</span> : null}
    </>
  );
  if (radio) {
    return (
      <label className="version-card version-card--choice" data-testid="version-card" data-version={card.versionId}>
        <input
          className="version-card__radio"
          type="radio"
          name={radio.name}
          value={card.versionId}
          checked={radio.checked}
          disabled={radio.disabled}
          onChange={radio.onChange}
          onKeyDown={radio.onKeyDown}
          aria-labelledby={originId}
          aria-describedby={rowsId}
        />
        {body}
      </label>
    );
  }
  return (
    <div className="version-card" data-testid="version-card" data-version={card.versionId}>
      {body}
    </div>
  );
}
