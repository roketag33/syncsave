import { describe, expect, it } from 'vitest';

import { accountUrl, decodeQr, purchaseUrl } from '../testing';
import { qrModules, qrPath, qrSide, quietZone } from './qr';

describe('qr', () => {
  it('E05-REQ-64, E05-REQ-69: the QR code of a link decodes to that link', () => {
    for (const url of [purchaseUrl, accountUrl, 'https://sync.example/prefix/buy?ref=spr_x']) {
      const modules = qrModules(url);
      expect(modules.length).toBeGreaterThanOrEqual(21);
      expect(modules.every((row) => row.length === modules.length)).toBe(true);
      expect(decodeQr(modules)).toBe(url);
    }
  });

  it('followup review: a character past Latin-1 is encoded as UTF-8, never garbled', () => {
    const url = 'https://sync.example/compte/accès?nom=Zoë&ville=東京';
    expect(decodeQr(qrModules(url))).toBe(url);
  });

  it('the path draws each dark module once, shifted by a quiet zone of 4 modules', () => {
    const modules = [
      [true, false],
      [false, true],
    ];
    expect(quietZone).toBe(4);
    expect(qrSide(modules)).toBe(10);
    expect(qrPath(modules)).toBe('M4 4h1v1h-1zM5 5h1v1h-1z');
  });
});
