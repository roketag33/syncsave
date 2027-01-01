// The pictures of the games: a few at a time, never one nobody waits for any
// more, and kept within a bound.
import { describe, expect, it } from 'vitest';
import type { LocalApi } from '../api/client';
import { atOnce, Pictures } from './pictures';

function fake() {
  const asked: string[] = [];
  const answers = new Map<string, { ok: (png: string) => void; no: () => void }>();
  const api = {
    gameImage: ({ image_id }: { image_id: string }) => {
      asked.push(image_id);
      return new Promise((resolve, reject) => answers.set(image_id, { ok: (png) => resolve({ png }), no: () => reject(new Error('unknown_image')) }));
    },
  } as unknown as LocalApi;
  return { api, asked, answers };
}
const settle = () => new Promise((resolve) => setTimeout(resolve));
const none = () => undefined;

describe('the pictures of the games', () => {
  it('are asked for a few at a time, and not at all once out of sight', async () => {
    const { api, asked, answers } = fake();
    const pictures = new Pictures(api);
    const forget = Array.from({ length: 300 }, (_, i) => pictures.want(`${i}`, none, none));
    expect(asked).toHaveLength(atOnce);
    // The player went past them all but the last.
    forget.slice(0, -1).forEach((f) => f());
    for (const id of [...asked]) answers.get(id)?.ok('AAAA');
    await settle();
    expect(asked).toHaveLength(atOnce + 1);
    expect(asked.at(-1)).toBe('299');
  });

  it('are read once for two games, and again after a failure', async () => {
    const { api, asked, answers } = fake();
    const pictures = new Pictures(api);
    const given: string[] = [];
    let failed = 0;
    pictures.want('a', (url) => given.push(url), () => failed++);
    pictures.want('a', (url) => given.push(url), () => failed++);
    answers.get('a')?.no();
    await settle();
    expect([asked, failed]).toEqual([['a'], 2]);
    pictures.want('a', (url) => given.push(url), none);
    answers.get('a')?.ok('AAAA');
    await settle();
    pictures.want('a', (url) => given.push(url), none);
    expect(given).toEqual(['data:image/png;base64,AAAA', 'data:image/png;base64,AAAA']);
    expect(asked).toEqual(['a', 'a']);
  });

  it('keep the last ones used, within the bound', async () => {
    const { api, asked, answers } = fake();
    const pictures = new Pictures(api, 250);
    const read = async (id: string) => {
      pictures.want(id, none, none);
      answers.get(id)?.ok('A'.repeat(78)); // 100 characters with its head
      await settle();
    };
    await read('a');
    await read('b');
    await read('a'); // kept, and used again
    await read('c'); // one too many: b goes
    expect(asked).toEqual(['a', 'b', 'c']);
    await read('a');
    expect(asked).toEqual(['a', 'b', 'c']);
    await read('b');
    expect(asked).toEqual(['a', 'b', 'c', 'b']);
  });
});
