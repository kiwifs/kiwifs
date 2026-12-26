/**
 * The `kiwi-data` blocks on the page being rendered.
 *
 * A dataset and the walkthrough that animates it should come from one source,
 * not two copies that drift. A `table` fence writes `fromData: <kind>` and
 * reads the records a `kiwi-data` block already declared — the same records
 * the server indexed for `FROM RECORDS "<kind>"`.
 *
 * Same tiny-store shape as `pageVars` and `playbackClock`: the data block and
 * the fence that reads it have no common React ancestor worth threading a
 * context through.
 */

import type { DataRecord } from "./dataBlock";

type Listener = () => void;

interface Entry {
  kind: string;
  records: DataRecord[];
  columns: string[];
}

interface Registration extends Entry {
  owner: object;
}

interface PageDataScope {
  byKind: Map<string, Registration[]>;
  listeners: Set<Listener>;
  version: number;
}

const DEFAULT_SCOPE = "";
const scopes = new Map<string, PageDataScope>();

function scopeOf(scope: string): PageDataScope {
  let s = scopes.get(scope);
  if (!s) {
    s = { byKind: new Map(), listeners: new Set(), version: 0 };
    scopes.set(scope, s);
  }
  return s;
}

function refresh(s: PageDataScope) {
  s.version += 1;
  for (const fn of s.listeners) fn();
}

export function subscribePageData(fn: Listener, scope = DEFAULT_SCOPE): () => void {
  const s = scopeOf(scope);
  s.listeners.add(fn);
  return () => {
    s.listeners.delete(fn);
    if (scope !== DEFAULT_SCOPE && s.listeners.size === 0 && s.byKind.size === 0) {
      scopes.delete(scope);
    }
  };
}

/** Changes whenever a block registers or unregisters. */
export function pageDataVersion(scope = DEFAULT_SCOPE): number {
  return scopes.get(scope)?.version ?? 0;
}

/**
 * Publish `records` under `kind`. `owner` identifies the block; without one
 * the records array stands in for it.
 */
export function registerPageData(
  kind: string,
  records: DataRecord[],
  columns: string[],
  owner: object = records,
  scope = DEFAULT_SCOPE,
) {
  if (!kind) return;
  const s = scopeOf(scope);
  const list = s.byKind.get(kind) ?? [];
  const at = list.findIndex((r) => r.owner === owner);
  if (at >= 0 && list[at]!.records === records && list[at]!.columns === columns) return;
  const entry: Registration = { kind, records, columns, owner };
  if (at >= 0) list[at] = entry;
  else list.push(entry);
  s.byKind.set(kind, list);
  refresh(s);
}

/** Withdraw `owner`'s records, or every block's under `kind` if no owner is given. */
export function unregisterPageData(kind: string, owner?: object, scope = DEFAULT_SCOPE) {
  const s = scopes.get(scope);
  if (!s) return;
  const list = s.byKind.get(kind);
  if (!list) return;
  if (owner === undefined) {
    s.byKind.delete(kind);
    refresh(s);
    return;
  }
  const at = list.findIndex((r) => r.owner === owner);
  if (at < 0) return;
  list.splice(at, 1);
  if (list.length === 0) s.byKind.delete(kind);
  refresh(s);
}

export function getPageData(kind: string, scope = DEFAULT_SCOPE): Entry | undefined {
  const list = scopes.get(scope)?.byKind.get(kind);
  return list?.[list.length - 1];
}

export function pageDataKinds(scope = DEFAULT_SCOPE): string[] {
  const s = scopes.get(scope);
  return s ? [...s.byKind.keys()] : [];
}

/** Test seam, and what a page navigation calls. */
export function resetPageData(scope?: string) {
  const key = typeof scope === "string" ? scope : DEFAULT_SCOPE;
  const s = scopes.get(key);
  if (!s) return;
  s.byKind.clear();
  refresh(s);
  if (key !== DEFAULT_SCOPE && s.listeners.size === 0) scopes.delete(key);
}
