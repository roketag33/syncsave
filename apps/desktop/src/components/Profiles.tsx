// The players of the account (AD-25, where they are Profiles): a section of the
// Settings, to name them and to add one.
import { useState } from 'react';
import type { LibraryResult } from '../api/client';
import type { LibraryChange } from '../hooks/useLibrary';
import type { Translate } from '../i18n';
import { libraryErrorKey, profileName } from '../model/library';

export function ProfilesSection({
  library,
  busy,
  t,
  onChange,
  onUse,
}: {
  library: LibraryResult;
  busy: boolean;
  t: Translate;
  onChange: LibraryChange;
  onUse: (id: string) => void;
}) {
  const [editing, setEditing] = useState<string | null>(null);
  const [name, setName] = useState('');
  const [error, setError] = useState<string | null>(null);
  const several = library.profiles.length > 1;
  const edit = (id: string, value: string) => {
    setEditing(id);
    setName(value);
    setError(null);
  };
  const save = async () => {
    if (editing === null || busy || name.trim() === '') return;
    setError(null);
    const body = editing === '' ? { name: name.trim() } : { id: editing, name: name.trim() };
    const outcome = await onChange((api) => api.putProfile(body));
    if (outcome.ok) setEditing(null);
    else setError(outcome.code);
  };
  return (
    <section className="settings__section" aria-labelledby="settings-profiles" data-testid="settings-profiles">
      <h3 id="settings-profiles">{t('desktop.profiles.title')}</h3>
      <p className="setup__secondary">{t('desktop.profiles.body')}</p>
      {several ? (
        <ul className="profiles">
          {library.profiles.map((p) => (
            <li key={p.id} className="profile" data-testid="profile" data-id={p.id}>
              <span className="profile__name">{profileName(p, t)}</span>
              {p.id === library.profile ? (
                <span className="profile__here">{t('desktop.profiles.here')}</span>
              ) : (
                <button type="button" className="link-button" onClick={() => onUse(p.id)} aria-disabled={busy || undefined}>
                  {t('desktop.profiles.use')}
                </button>
              )}
              <button type="button" className="link-button" onClick={() => edit(p.id, p.name ?? '')}>
                {t('desktop.devices.rename')}
              </button>
            </li>
          ))}
        </ul>
      ) : null}
      {editing !== null ? (
        <form
          className="setup__field"
          onSubmit={(e) => {
            e.preventDefault();
            void save();
          }}
        >
          <label className="setup__name">
            <span>{t('desktop.profiles.name_label')}</span>
            <input type="text" value={name} onChange={(e) => setName(e.target.value)} maxLength={64} autoComplete="off" />
          </label>
          <button type="submit" className="button button--primary" disabled={name.trim() === ''} aria-disabled={busy || undefined}>
            {t('desktop.devices.save')}
          </button>
          <button type="button" className="button button--ghost" onClick={() => setEditing(null)}>
            {t('desktop.action.cancel')}
          </button>
        </form>
      ) : (
        <button type="button" className="button button--secondary" onClick={() => edit('', '')}>
          {t('desktop.profiles.add')}
        </button>
      )}
      {error !== null ? (
        <p className="setup__error" role="alert">
          {t(libraryErrorKey(error))}
        </p>
      ) : null}
    </section>
  );
}
