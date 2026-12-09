// Attention banners above the tabs (EXPERIENCE, navigation rules): saves
// to decide and problems. The list of conflicts arrives with story 4.2; the
// problems banner opens Problems (ECR-24).
import type { Translate } from '../i18n';
import { PillGlyph } from './StatusPill';

export function Banners({
  conflicts,
  problems,
  t,
  onViewProblems,
}: {
  conflicts: number;
  problems: number;
  t: Translate;
  onViewProblems: () => void;
}) {
  if (conflicts === 0 && problems === 0) return null;
  return (
    <div className="banners">
      {conflicts > 0 ? (
        <div className="banner banner--attention" data-testid="banner-conflicts">
          <PillGlyph icon="pages" />
          <span>{t('desktop.conflicts', { n: conflicts })}</span>
        </div>
      ) : null}
      {problems > 0 ? (
        <div className="banner banner--error" data-testid="banner-problems">
          <PillGlyph icon="triangle" />
          <span>{t('desktop.problems_count', { n: problems })}</span>
          <button type="button" className="button button--secondary" onClick={onViewProblems}>
            {t('desktop.action.view')}
          </button>
        </div>
      ) : null}
    </div>
  );
}
