// The typed client of the local API, generated from the contract
// (E04-REQ-21), bound to a transport. Every read and every change of the
// state of the saves goes through it (E04-REQ-01, AD-03).
import { createLocalApi, type LocalApi } from './generated/operations';
import type { components } from './generated/schema';
import type { Transport } from './transport';

export type StatusResult = components['schemas']['StatusResult'];
export type StatusSave = components['schemas']['StatusSave'];
export type StatusBinding = components['schemas']['StatusBinding'];
export type SaveKey = components['schemas']['SaveKey'];
export type StateCode = components['schemas']['State'];
export type SyncResult = components['schemas']['SyncResult'];
export type SyncItem = components['schemas']['SyncItem'];
export type ConflictsResult = components['schemas']['ConflictsResult'];
export type ConflictEntry = components['schemas']['ConflictEntry'];
export type ConflictVersions = components['schemas']['ConflictVersions'];
export type HistoryResult = components['schemas']['HistoryResult'];
export type HistoryEntry = components['schemas']['HistoryEntry'];
export type ResolveResult = components['schemas']['ResolveResult'];
export type RestoreResult = components['schemas']['RestoreResult'];
export type LibraryResult = components['schemas']['LibraryResult'];
export type LibraryGame = components['schemas']['LibraryGame'];
export type LibraryPlaythrough = components['schemas']['LibraryPlaythrough'];
export type LibraryProfile = components['schemas']['LibraryProfile'];
export type Covers = components['schemas']['Covers'];
export type CoversRequest = components['schemas']['CoversRequest'];
export type OpenGameRequest = components['schemas']['OpenGameRequest'];
export type OpenGameResult = components['schemas']['OpenGameResult'];
export type ScanResult = components['schemas']['ScanResult'];
export type LaunchState = components['schemas']['LaunchState'];
export type LaunchesResult = components['schemas']['LaunchesResult'];

export type { LocalApi };

export function createClient(transport: Transport): LocalApi {
  return createLocalApi(transport);
}
