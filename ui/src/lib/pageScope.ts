import { createContext, useContext } from "react";
import { resetClocks } from "@kw/widgets/playbackClock";
import { resetPageData } from "./pageData";
import { resetPageVars } from "./pageVars";

export const DEFAULT_PAGE_SCOPE = "";
export const SPLIT_PAGE_SCOPE = "split";

export const PageScopeContext = createContext<string>(DEFAULT_PAGE_SCOPE);

export function usePageScope(): string {
  return useContext(PageScopeContext);
}

interface ScopeEntry {
  path: string | null;
  panes: Set<object>;
}

/**
 * Playback clocks, `{% range %}` variables and `kiwi-data` records belong to
 * the pane and page they were declared on. Module-level per pane scope so
 * remounting the same page in a pane (closing its editor) keeps them, while
 * navigating that pane to another page clears only that pane's stores without
 * disturbing the other pane in a split view.
 */
const scopes = new Map<string, ScopeEntry>();

function scopeEntry(scope: string): ScopeEntry {
  let entry = scopes.get(scope);
  if (!entry) {
    entry = { path: null, panes: new Set() };
    scopes.set(scope, entry);
  }
  return entry;
}

/** `pane` identifies one mounted page view; pass it to `leavePageScope` on unmount. */
export function enterPageScope(pane: object, path: string, scope = DEFAULT_PAGE_SCOPE) {
  const entry = scopeEntry(scope);
  entry.panes.add(pane);
  if (entry.path === path) return;
  entry.path = path;
  resetClocks(scope);
  resetPageVars(scope);
  resetPageData(scope);
}

export function leavePageScope(pane: object, scope = DEFAULT_PAGE_SCOPE) {
  const entry = scopes.get(scope);
  if (!entry) return;
  entry.panes.delete(pane);
}

/** Forget all widget state owned by `scope` (e.g. when closing a split pane). */
export function clearPageScope(scope = DEFAULT_PAGE_SCOPE) {
  scopes.delete(scope);
  resetClocks(scope);
  resetPageVars(scope);
  resetPageData(scope);
}
