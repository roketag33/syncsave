// The pictures of the games, read from the local API as they come near: a few
// at a time, the ones still wanted only, and kept within a bound. An id is the
// hash of its content: a picture never goes stale.
import type { LocalApi } from '../api/client';

/** How many are asked for at once. */
export const atOnce = 4;
/** What is kept of them, in characters: some hundred covers, thousands of icons. */
export const keptCharacters = 32 * 1024 * 1024;

interface Wanted {
  id: string;
  give: (url: string) => void;
  fail: () => void;
}

export class Pictures {
  /** The last one used comes last. */
  private readonly kept = new Map<string, string>();
  private size = 0;
  private waiting: Wanted[] = [];
  private readonly reading = new Map<string, Wanted[]>();

  constructor(
    private readonly api: LocalApi,
    private readonly bound = keptCharacters,
  ) {}

  /** Gives the picture, now when it is kept; the function returned says that nobody waits for it any more. */
  want(id: string, give: (url: string) => void, fail: () => void): () => void {
    const url = this.kept.get(id);
    if (url !== undefined) {
      this.kept.delete(id);
      this.kept.set(id, url);
      give(url);
      return () => undefined;
    }
    const one = { id, give, fail };
    const same = this.reading.get(id);
    if (same) same.push(one);
    else this.waiting.push(one);
    this.next();
    return () => {
      this.waiting = this.waiting.filter((w) => w !== one);
      const read = this.reading.get(id);
      if (read) this.reading.set(id, read.filter((w) => w !== one));
    };
  }

  private next(): void {
    while (this.reading.size < atOnce) {
      // The last one that came near is the one the player looks at.
      const one = this.waiting.pop();
      if (!one) return;
      const { id } = one;
      this.reading.set(id, [one, ...this.waiting.filter((w) => w.id === id)]);
      this.waiting = this.waiting.filter((w) => w.id !== id);
      const done = (tell: (w: Wanted) => void) => {
        const all = this.reading.get(id) ?? [];
        this.reading.delete(id);
        all.forEach(tell);
        this.next();
      };
      this.api.gameImage({ image_id: id }).then(
        (image) => {
          const url = `data:image/png;base64,${image.png}`;
          this.keep(id, url);
          done((w) => w.give(url));
        },
        () => done((w) => w.fail()),
      );
    }
  }

  private keep(id: string, url: string): void {
    this.kept.set(id, url);
    this.size += url.length;
    for (const [old, was] of this.kept) {
      if (this.size <= this.bound || old === id) break;
      this.kept.delete(old);
      this.size -= was.length;
    }
  }
}

const all = new WeakMap<LocalApi, Pictures>();

export function picturesOf(api: LocalApi): Pictures {
  let pictures = all.get(api);
  if (!pictures) all.set(api, (pictures = new Pictures(api)));
  return pictures;
}
