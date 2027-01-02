// The application of macOS opened from the disk image or the downloads: it does
// not start with the session nor update itself there. One line says what to do.
import type { Translate } from '../i18n';
import { PillGlyph } from './StatusPill';

export function MisplacedBanner({ misplaced, t }: { misplaced: boolean; t: Translate }) {
  if (!misplaced) return null;
  return (
    <div className="banners">
      <div className="banner banner--attention" role="status" data-testid="banner-misplaced">
        <PillGlyph icon="arrow-down" />
        <span>{t('desktop.misplaced')}</span>
      </div>
    </div>
  );
}
