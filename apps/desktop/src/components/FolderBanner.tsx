// What a player who opens the window reads while macOS waits for their answer
// about a folder: until then, nothing is read, sent nor received.
import type { StatusResult } from '../api/client';
import type { Translate } from '../i18n';
import { PillGlyph } from './StatusPill';

export function FolderBanner({ status, t }: { status: StatusResult | null; t: Translate }) {
  if (status?.folder_access !== 'waiting') return null;
  return (
    <div className="banners">
      <div className="banner banner--attention" role="status" data-testid="banner-folder">
        <PillGlyph icon="triangle" />
        <span>{t('desktop.folder_waiting')}</span>
      </div>
    </div>
  );
}
