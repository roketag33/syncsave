// Cartridges or covers, and the agreement of the player to download the covers
// that are missing (GET and POST /v1/covers). The Daemon downloads, from the
// device, only once the player agreed and while the shelf shows covers; an
// older one has no covers, and the look is then kept by this window alone.
import { useCallback, useEffect, useRef, useState } from 'react';
import type { Covers, CoversRequest, LocalApi } from '../api/client';
import { DaemonUnreachableError } from '../api/transport';
import type { Lang } from '../i18n';
import { keepLook, readLook, type Look } from '../model/shelf';
import { errorCode, type Outcome } from './useDaemon';

/** How often the library is read again while covers arrive, and how many times without a new one. */
export const coversEveryMs = 5_000;
export const coversPatience = 24;

export interface CoversView {
  /** Null while it is not known, and with a Daemon that downloads none. */
  covers: Covers | null;
  look: Look;
  turn(look: Look): void;
  /** Reads the covers once, after a status; never rejects. */
  follow(): Promise<void>;
  /** The answer of the player, on the shelf or in the Settings. */
  answer(allowed: boolean): Promise<Outcome<Covers>>;
}

/** `lang`: the covers come in this language when the game has no region of its own. */
export function useCovers(api: LocalApi, lang: Lang): CoversView {
  const [covers, setCovers] = useState<Covers | null>(null);
  const [look, setLook] = useState<Look>(() => readLook() ?? 'carts');
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const send = useCallback(
    async (body: CoversRequest): Promise<Outcome<Covers>> => {
      try {
        const value = await api.setCovers(body);
        if (mounted.current) setCovers(value);
        return { ok: true, value };
      } catch (err) {
        return { ok: false, code: errorCode(err) };
      }
    },
    [api],
  );

  const asked = useRef(false);
  const follow = useCallback(async () => {
    if (asked.current) return;
    asked.current = true;
    let value: Covers;
    try {
      value = await api.covers();
    } catch (err) {
      // A Daemon that did not answer is asked again; an older one has none.
      if (err instanceof DaemonUnreachableError) asked.current = false;
      return;
    }
    if (!mounted.current) return;
    setCovers(value);
    const chosen = readLook();
    if (chosen === null) setLook(value.shown ? 'covers' : 'carts');
    // What this window shows is what the Daemon must know.
    else if ((chosen === 'covers') !== value.shown) await send(chosen === 'covers' ? { shown: true, language: lang } : { shown: false });
  }, [api, lang, send]);

  const known = covers !== null;
  const turn = useCallback(
    (next: Look) => {
      keepLook(next);
      setLook(next);
      if (known) void send(next === 'covers' ? { shown: true, language: lang } : { shown: false });
    },
    [known, lang, send],
  );
  const answer = useCallback((allowed: boolean) => send(allowed ? { allowed, language: lang } : { allowed }), [lang, send]);

  return { covers, look, turn, follow, answer };
}

/**
 * Covers arrive one by one: the library is read again while some do. Tells
 * whether the shelf still waits for them: no more once none came for long.
 */
export function useArrivingCovers({ covers, look }: CoversView, missing: number, reload: () => Promise<void>): boolean {
  const arriving = look === 'covers' && covers?.allowed === true && covers.available && missing > 0;
  // How many were missing when it was given up; another number starts again.
  const [tired, setTired] = useState<number | null>(null);
  // After a yes, what is to come is known at once.
  useEffect(() => {
    if (arriving) void reload();
  }, [arriving, reload]);
  useEffect(() => {
    if (!arriving) return;
    let left = coversPatience;
    const timer = setInterval(() => {
      if (document.visibilityState !== 'visible') return;
      if (left-- > 0) return void reload();
      clearInterval(timer);
      setTired(missing);
    }, coversEveryMs);
    return () => clearInterval(timer);
  }, [arriving, missing, reload]);
  return arriving && tired !== missing;
}
