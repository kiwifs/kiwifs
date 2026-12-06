/**
 * Split view: a second, independently navigable page pane beside the main one.
 *
 * The main pane is the page in the URL. The secondary pane lives in
 * sessionStorage, so it survives a reload of the tab without leaking into
 * links someone else opens.
 */

import { createContext, useContext } from "react";
import { isExcalidrawFile, isMarkdown } from "./paths";

export type SplitPane = {
  /** The space the page belongs to; null is the primary space, as in `getCurrentSpace`. */
  space: string | null;
  path: string;
  /** A revision shown read-only instead of the live file ("Compare with current"). */
  version?: string;
};

export type SplitViewState = {
  pane: SplitPane | null;
  /** Width of the secondary pane, as a percentage of the content area. */
  size: number;
};

export const SPLIT_VIEW_STORAGE_KEY = "kiwifs-split-view";
export const SPLIT_DEFAULT_SIZE = 50;
export const SPLIT_MIN_SIZE = 20;
export const SPLIT_MAX_SIZE = 100 - SPLIT_MIN_SIZE;

export const EMPTY_SPLIT_VIEW: SplitViewState = { pane: null, size: SPLIT_DEFAULT_SIZE };

export function clampSplitSize(size: unknown): number {
  if (typeof size !== "number" || !Number.isFinite(size)) return SPLIT_DEFAULT_SIZE;
  return Math.min(SPLIT_MAX_SIZE, Math.max(SPLIT_MIN_SIZE, size));
}

/**
 * Whether a path can be shown in the secondary pane. Canvases and
 * whiteboards have full-screen editors of their own, so they open there.
 */
export function canOpenInSplit(path: string | null | undefined): path is string {
  return !!path && isMarkdown(path) && !isExcalidrawFile(path);
}

function parsePane(raw: unknown): SplitPane | null {
  if (!raw || typeof raw !== "object") return null;
  const { space, path, version } = raw as Record<string, unknown>;
  if (typeof path !== "string" || !canOpenInSplit(path)) return null;
  if (space !== null && (typeof space !== "string" || !space)) return null;
  const pane: SplitPane = { space, path };
  if (typeof version === "string" && version) pane.version = version;
  return pane;
}

/** Read stored state, dropping anything malformed rather than failing. */
export function parseSplitView(raw: string | null): SplitViewState {
  if (!raw) return EMPTY_SPLIT_VIEW;
  let data: unknown;
  try {
    data = JSON.parse(raw);
  } catch {
    return EMPTY_SPLIT_VIEW;
  }
  if (!data || typeof data !== "object") return EMPTY_SPLIT_VIEW;
  const { pane, size } = data as Record<string, unknown>;
  return { pane: parsePane(pane), size: clampSplitSize(size) };
}

export function loadSplitView(): SplitViewState {
  try {
    return parseSplitView(sessionStorage.getItem(SPLIT_VIEW_STORAGE_KEY));
  } catch {
    return EMPTY_SPLIT_VIEW;
  }
}

export function saveSplitView(state: SplitViewState) {
  try {
    sessionStorage.setItem(SPLIT_VIEW_STORAGE_KEY, JSON.stringify(state));
  } catch {
    // Storage can be full or disabled; the split still works for this page load.
  }
}

/**
 * The pane to show for `space`. A pane opened in another space stays stored
 * but hidden, so switching spaces never shows a path that does not exist there.
 */
export function visibleSplitPane(state: SplitViewState, space: string | null): SplitPane | null {
  return state.pane && state.pane.space === space ? state.pane : null;
}

/**
 * Opens a page in the secondary pane. Null where split view is unavailable
 * (outside the app shell, or on a small screen), so callers can hide the
 * menu item instead of offering one that does nothing.
 */
export const OpenInSplitContext = createContext<((path: string) => void) | null>(null);

export function useOpenInSplit(): ((path: string) => void) | null {
  return useContext(OpenInSplitContext);
}
