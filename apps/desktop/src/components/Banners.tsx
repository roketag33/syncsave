// Attention banners above the tabs (EXPERIENCE, navigation rules): saves
// to decide, which opens the list of Conflicts (ECR-19, E04-REQ-38), and
// problems, which opens Problems (ECR-24).
import type { Translate } from '../i18n';
import { PillGlyph } from './StatusPill';

export function Banners({
  conflicts,
  problems,
  t,
  onViewConflicts,
  onViewProblems,
}: {
  conflicts: number;
  problems: number;
  t: Translate;
  onViewConflicts: () => void;
  onViewProblems: () => void;
}) {
  if (conflicts === 0 && problems === 0) return null;
  return (
    <div className="banners">
      {conflicts > 0 ? (
        <div className="banner banner--attention" data-testid="banner-conflicts">
          <PillGlyph icon="pages" />
          <span>{t('desktop.conflicts', { n: conflicts })}</span>
          <button type="button" className="button button--secondary" onClick={onViewConflicts} aria-label={t('desktop.action.view_conflicts')}>
            {t('desktop.action.view')}
          </button>
        </div>
      ) : null}
      {problems > 0 ? (
        <div className="banner banner--error" data-testid="banner-problems">
          <PillGlyph icon="triangle" />
          <span>{t('desktop.problems_count', { n: problems })}</span>
          <button type="button" className="button button--secondary" onClick={onViewProblems} aria-label={t('desktop.action.view_problems')}>
            {t('desktop.action.view')}
          </button>
        </div>
      ) : null}
    </div>
  );
}
