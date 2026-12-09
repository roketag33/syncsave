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

export type { LocalApi };

export function createClient(transport: Transport): LocalApi {
  return createLocalApi(transport);
}
