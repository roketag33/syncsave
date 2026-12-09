// Tests of the reads of the open Conflicts by the polling hook: never two
// requests in flight, a read asked during a status done by that status,
// and a slow read that follows Conflicts born or decided on another Device.
import { act, renderHook, waitFor } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { createClient } from '../api/client';
import { binding, conflictEntry, conflictVersion, deferred, FakeTransport, save, statusOf, titleA, titleB, versionA, versionB } from '../test/fixtures';
import { conflictsRefreshMs, useDaemon } from './useDaemon';

const versions = [
  conflictVersion({ version_id: versionB, device_name: 'Synthetic Deck' }),
  conflictVersion({ version_id: versionA, this_device: true }),
];

function repoll() {
  return act(async () => {
    document.dispatchEvent(new Event('visibilitychange'));
  });
}

describe('reads of the Conflicts', () => {
  it('leaves a read asked during a status to that status, after it, and reads once', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'conflict')])]);
    fake.conflicts = { conflicts: [conflictEntry(titleA, versions)], offline: false };
    let inFlight = 0;
    let most = 0;
    let held: ReturnType<typeof deferred<void>> | null = null;
    let statusAsked = 0;
    const call = fake.call.bind(fake);
    fake.call = async (method, path, options) => {
      inFlight++;
      most = Math.max(most, inFlight);
      try {
        if (path === '/v1/status') statusAsked++;
        if (held && path === '/v1/status') await held.promise;
        return await call(method, path, options);
      } finally {
        inFlight--;
      }
    };
    const api = createClient(fake);
    const { result } = renderHook(() => useDaemon(api, fake));
    await waitFor(() => expect(fake.callsTo('GET', '/v1/conflicts')).toHaveLength(1));

    // A status held in flight; a decision asks for the Conflicts meanwhile.
    held = deferred<void>();
    const gate = held;
    await repoll();
    await waitFor(() => expect(statusAsked).toBe(2));
    let done = false;
    let loading!: Promise<void>;
    act(() => {
      loading = result.current[1].loadConflicts().then(() => {
        done = true;
      });
    });
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 20));
    });
    expect(fake.callsTo('GET', '/v1/conflicts')).toHaveLength(1);
    expect(done).toBe(false);

    await act(async () => {
      gate.resolve();
      await loading;
    });
    expect(fake.callsTo('GET', '/v1/conflicts')).toHaveLength(2);
    const paths = fake.calls.map((c) => c.path);
    expect(paths.lastIndexOf('/v1/conflicts')).toBeGreaterThan(paths.lastIndexOf('/v1/status'));
    expect(most).toBe(1);
  });

  it('reads the Conflicts again at a slow pace even when the status shows no change', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    fake.conflicts = { conflicts: [], offline: false };
    let clock = 1_000;
    const now = () => clock;
    const api = createClient(fake);
    const { result } = renderHook(() => useDaemon(api, fake, now));
    await waitFor(() => expect(fake.callsTo('GET', '/v1/conflicts')).toHaveLength(1));

    await repoll();
    await waitFor(() => expect(fake.callsTo('GET', '/v1/status')).toHaveLength(2));
    expect(fake.callsTo('GET', '/v1/conflicts')).toHaveLength(1);

    // A Conflict born on another Device: this status does not show it.
    fake.conflicts = { conflicts: [conflictEntry(titleB, versions, { known_here: false })], offline: false };
    clock += conflictsRefreshMs;
    await repoll();
    await waitFor(() => expect(fake.callsTo('GET', '/v1/conflicts')).toHaveLength(2));
    await waitFor(() => expect(result.current[0].conflicts?.conflicts).toHaveLength(1));
  });
});
