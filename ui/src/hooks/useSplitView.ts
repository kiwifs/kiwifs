import { useCallback, useEffect, useState } from "react";
import {
  clampSplitSize,
  loadSplitView,
  saveSplitView,
  visibleSplitPane,
  type SplitPane,
  type SplitViewState,
} from "@kw/lib/splitView";

export type SplitView = {
  /** The secondary pane for the current space, or null when there is none. */
  pane: SplitPane | null;
  /** Width of the secondary pane, as a percentage of the content area. */
  size: number;
  open: (path: string, version?: string) => void;
  /** Show another live page in the secondary pane. */
  navigate: (path: string) => void;
  close: () => void;
  resize: (size: number) => void;
};

/**
 * The secondary pane of the split view, kept in sessionStorage so it survives
 * a reload of the tab. `space` is `getCurrentSpace()`.
 */
export function useSplitView(space: string | null): SplitView {
  const [state, setState] = useState<SplitViewState>(loadSplitView);

  useEffect(() => {
    saveSplitView(state);
  }, [state]);

  const open = useCallback(
    (path: string, version?: string) =>
      setState((s) => ({ ...s, pane: version ? { space, path, version } : { space, path } })),
    [space],
  );
  const navigate = useCallback(
    (path: string) => setState((s) => (s.pane ? { ...s, pane: { space: s.pane.space, path } } : s)),
    [],
  );
  const close = useCallback(() => setState((s) => (s.pane ? { ...s, pane: null } : s)), []);
  const resize = useCallback((size: number) => {
    const next = clampSplitSize(size);
    setState((s) => (s.size === next ? s : { ...s, size: next }));
  }, []);

  return { pane: visibleSplitPane(state, space), size: state.size, open, navigate, close, resize };
}
