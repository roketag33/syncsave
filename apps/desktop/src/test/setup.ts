import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterEach } from 'vitest';

afterEach(() => {
  cleanup();
  // Node-environment tests (dev/) have no storage.
  if (typeof window !== 'undefined') window.localStorage.clear();
});
