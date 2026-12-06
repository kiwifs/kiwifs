import { resetClocks } from "@kw/widgets/playbackClock";
import { resetPageData } from "./pageData";
import { resetPageVars } from "./pageVars";

/**
 * Playback clocks, `{% range %}` variables and `kiwi-data` records belong to
 * the page they were declared on. Module-level so remounting the same page
 * (closing the editor) keeps them, while arriving at another page clears them.
 *
 * The stores are shared by every page on screen. While a split view shows two
 * pages, neither may clear them: that would wipe the other page's widgets,
 * which registered once on mount and will not register again.
 */
let scopedPagePath: string | null = null;
const panes = new Map<object, string>();

/** `pane` identifies one mounted page view; pass it to `leavePageScope` on unmount. */
export function enterPageScope(pane: object, path: string) {
  panes.set(pane, path);
  if (panes.size > 1 || path === scopedPagePath) return;
  scopedPagePath = path;
  resetClocks();
  resetPageVars();
  resetPageData();
}

export function leavePageScope(pane: object) {
  panes.delete(pane);
  // The page left on screen owns the stores now, so remounting it keeps them.
  if (panes.size === 1) scopedPagePath = [...panes.values()][0]!;
}
