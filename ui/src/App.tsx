import { useCallback, useEffect, useRef, useState } from "react";
import {
  CalendarDays,
  Clock4,
  Columns3,
  Database,
  HelpCircle,
  LayoutGrid,
  Moon,
  Network,
  Palette,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
  PenTool,
  Presentation,
  Search as SearchIcon,
  Sun,
} from "lucide-react";
import { undoFileOp } from "@kw/stores/fileOpsStore";
import type { KiwiTreeHandle } from "./components/KiwiTree";
import { AppSidebar } from "./components/AppSidebar";
import type { TreeSortMode } from "./lib/treeTransform";
import { shouldRefreshTreeImmediately } from "./lib/treeRefresh";
import { usePublishedPagesStore } from "./stores/publishedPagesStore";
import { KiwiPage } from "./components/KiwiPage";
import { KiwiEditor, type SaveHandle } from "./components/KiwiEditor";
import { KiwiSearch } from "./components/KiwiSearch";
import { KiwiGraph } from "./components/KiwiGraph";
import { KiwiHistory } from "./components/KiwiHistory";
import { KiwiData } from "./components/KiwiData";
import { KiwiRefactor } from "./components/KiwiRefactor";
import { KiwiBases } from "./components/KiwiBases";
import { KiwiCanvasScreen } from "./components/KiwiCanvasScreen";
import { KiwiWhiteboardScreen } from "./components/KiwiWhiteboardScreen";
import { KiwiTimeline } from "./components/KiwiTimeline";
import { KiwiCalendar } from "./components/KiwiCalendar";
import { KiwiKanban } from "./components/KiwiKanban";
import { KiwiThemeEditor } from "./components/KiwiThemeEditor";
import { KiwiRecentStart } from "./components/KiwiRecentStart";
import { KiwiSplitLayout, KiwiSplitPane } from "./components/KiwiSplitPane";
import { KanbanDragProvider } from "./components/kanban/KanbanDragProvider";
import { NewPageDialog } from "./components/NewPageDialog";
import { KeyboardShortcuts } from "./components/KeyboardShortcuts";
import { dispatchPageChanged, getHostConfig, getToolbarBuiltinViews } from "./lib/hostConfig";
import {
  filterToolbarViewsByFeatures,
  resolveToolbarViews,
  type ToolbarBuiltinViewId,
} from "./lib/toolbarComposition";
import { useRecentPages } from "./hooks/useRecentPages";
import { useStarredPages } from "./hooks/useStarredPages";
import { usePinnedPages } from "./hooks/usePinnedPages";
import { useKeybindings } from "./hooks/useKeybindings";
import { useUIConfig } from "./hooks/useUIConfig";
import { usePreferences } from "./hooks/usePreferences";
import { useSplitView } from "./hooks/useSplitView";
import { viewFromEditorMode } from "./lib/editorMode";
import { formatChordDisplay, isBareHelpKey, matchBoundAction, type KeybindingAction } from "./lib/kiwiKeybindings";
import { resolveOverlayDismiss } from "./lib/overlayDismiss";
import { hasDeepLinkPath, resolveDashboardPath, resolveStartPage, shouldApplyStartPage } from "./lib/startPage";
import { formatDocumentTitle } from "./lib/pageTitle";
import { useUIConfigStore } from "./lib/uiConfigStore";
import { Button } from "./components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "./components/ui/tooltip";
import {
  api,
  getCurrentSpace,
  getEffectiveSpace,
  getPrimarySpace,
  getSpaceEpoch,
  setCurrentSpace,
  setPrimarySpace,
  sseUrl,
  type TreeEntry,
} from "./lib/api";
import {
  buildSpaceLocation,
  parseLegacySpaceLocation,
  parseSpaceLocation,
  planHistoryWrite,
  preservedUrlSuffix,
  spaceForLocation,
} from "./lib/spaceUrl";
import { migrateSpaceScopedKeys } from "./lib/spaceStorage";
import { useTheme } from "./hooks/useTheme";
import { isMarkdown, isCanvasFile, isExcalidrawFile } from "./lib/paths";
import { canOpenInSplit, OpenInSplitContext } from "./lib/splitView";
import { type TreeRevealRequest } from "./lib/treeReveal";
import { invalidatePagePreview } from "./lib/pagePreview";
import { HostToolbarActions } from "./components/HostToolbarActions";

// The URL the app was opened with. Captured once, because the app rewrites
// window.location as it boots and the reconciliation below still needs to see
// what the user actually asked for.
const entryPathname = typeof window !== "undefined" ? window.location.pathname : "/";
const entryHash = typeof window !== "undefined" ? window.location.hash : "";
const entryLocation = parseSpaceLocation(entryPathname, entryHash);

// Resolve the space before the first render. Doing this at import time —
// rather than in an effect after /api/spaces resolves — means the very first
// tree and page requests already go to the right space, and activePath never
// transiently holds a space segment.
//
// The URL outranks the remembered space whenever it identifies a page, so a
// given link always opens the same page for everyone. Only a bare "/" defers
// to localStorage, since it names no page and reopening the app where you left
// off is the friendlier default.
if (entryLocation.space) {
  setCurrentSpace(entryLocation.space);
} else if (entryLocation.path) {
  setCurrentSpace(null);
}

function getInitialActivePath(): string | null {
  if (typeof window === "undefined") return null;
  const demoPath = getHostConfig().demo?.initialPath;
  if (demoPath) return demoPath;
  return entryLocation.path;
}

export default function App() {
  const [tree, setTree] = useState<TreeEntry | null>(null);
  const [activePath, setActivePath] = useState<string | null>(getInitialActivePath);
  const [treeLoading, setTreeLoading] = useState(true);
  const [editing, setEditing] = useState(false);
  const [refreshKey, setRefreshKey] = useState(0);
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState<string | undefined>();
  const [newOpen, setNewOpen] = useState(false);
  const [newFolder, setNewFolder] = useState<string | undefined>();
  const [graphOpen, setGraphOpen] = useState(false);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [dataOpen, setDataOpen] = useState(false);
  const [refactorOpen, setRefactorOpen] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [basesOpen, setBasesOpen] = useState(false);
  const [canvasOpen, setCanvasOpen] = useState(false);
  const [initialCanvasPath, setInitialCanvasPath] = useState<string | null>(null);
  const [whiteboardOpen, setWhiteboardOpen] = useState(false);
  const [initialWhiteboardPath, setInitialWhiteboardPath] = useState<string | null>(null);
  const [timelineOpen, setTimelineOpen] = useState(false);
  const [calendarOpen, setCalendarOpen] = useState(false);
  const [kanbanOpen, setKanbanOpen] = useState(false);
  const [themeEditorOpen, setThemeEditorOpen] = useState(false);
  const [treeRevealRequest, setTreeRevealRequest] = useState<TreeRevealRequest | null>(null);
  const treeRef = useRef<KiwiTreeHandle>(null);
  const treeFilterRef = useRef<HTMLInputElement>(null);
  const [treeFilter, setTreeFilter] = useState("");
  const [treeSortMode, setTreeSortMode] = useState<TreeSortMode>(() => {
    try {
      const v = localStorage.getItem("kiwifs-tree-sort");
      return v === "type" ? "type" : "name";
    } catch {
      return "name";
    }
  });

  // Close all full-screen views. Called before opening a new one so only one
  // view is ever active — the ternary render chain in <main> checks them in
  // priority order and the first truthy one wins.
  const closeAllViews = useCallback(() => {
    setBasesOpen(false);
    setCanvasOpen(false);
    setWhiteboardOpen(false);
    setTimelineOpen(false);
    setCalendarOpen(false);
    setKanbanOpen(false);
    setDataOpen(false);
    setRefactorOpen(false);
    setGraphOpen(false);
    setHistoryOpen(false);
    setThemeEditorOpen(false);
  }, []);

  const [isMobile, setIsMobile] = useState(() => typeof window !== "undefined" && window.innerWidth < 768);
  useEffect(() => {
    const mq = window.matchMedia("(max-width: 767px)");
    const onChange = (e: MediaQueryListEvent) => setIsMobile(e.matches);
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);

  const [sidebarOpen, setSidebarOpen] = useState(() => {
    if (typeof window !== "undefined" && window.innerWidth < 768) return false;
    try { return localStorage.getItem("kiwifs-sidebar") !== "collapsed"; } catch { return true; }
  });

  const { prefs, loaded: prefsLoaded, updatePreferences } = usePreferences();
  const branding = useUIConfigStore((s) => s.branding);
  const features = useUIConfigStore((s) => s.features);
  const serverToolbarViews = useUIConfigStore((s) => s.toolbarViews);
  const toolbarViews = filterToolbarViewsByFeatures(
    resolveToolbarViews(
      serverToolbarViews === undefined ? null : serverToolbarViews,
      getToolbarBuiltinViews(),
    ),
    features,
  );

  useEffect(() => {
    if (!prefsLoaded || prefs.sidebar_collapsed === undefined) return;
    if (typeof window !== "undefined" && window.innerWidth < 768) return;
    setSidebarOpen(!prefs.sidebar_collapsed);
  }, [prefsLoaded, prefs.sidebar_collapsed]);

  const toggleSidebar = useCallback((open: boolean) => {
    setSidebarOpen(open);
    if (!isMobile) {
      try { localStorage.setItem("kiwifs-sidebar", open ? "open" : "collapsed"); } catch {}
      updatePreferences({ sidebar_collapsed: !open });
    }
  }, [isMobile, updatePreferences]);

  const [sidebarWidth, setSidebarWidth] = useState(() => {
    try {
      const saved = localStorage.getItem("kiwifs-sidebar-width");
      return saved ? Math.max(200, Math.min(480, parseInt(saved, 10))) : 272;
    } catch { return 272; }
  });
  const resizing = useRef(false);
  const { theme, toggleTheme, preset, setPreset, presets, presetErrors, themeLocked } = useTheme({
    serverPrefs: prefsLoaded ? prefs : null,
    onPresetChange: (preset) => updatePreferences({ theme: preset }),
  });

  useEffect(() => {
    if (themeLocked && themeEditorOpen) {
      setThemeEditorOpen(false);
    }
  }, [themeLocked, themeEditorOpen]);
  const currentSpace = getEffectiveSpace();
  const { recent, recordVisit } = useRecentPages(currentSpace);
  const { starred, toggle: toggleStar, isStarred } = useStarredPages(currentSpace);
  const { pinned, toggle: togglePin, isPinned } = usePinnedPages(currentSpace);
  const { bindings, conflicts } = useKeybindings();
  const split = useSplitView(getCurrentSpace());
  const { config: uiConfig, loaded: uiConfigLoaded } = useUIConfig();
  const resolvedStartPage = resolveStartPage(uiConfig.startPage);
  const editorRef = useRef<SaveHandle | null>(null);
  const splitEditorRef = useRef<SaveHandle | null>(null);
  const [spaceKey, setSpaceKey] = useState(0);
  const [spaceReady, setSpaceReady] = useState(false);
  const refreshPublishedPages = usePublishedPagesStore((state) => state.refresh);
  const treeReconcileTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const lastLocalTreeMutationAtRef = useRef(0);
  const suppressTreeEventsUntilRef = useRef(0);
  const stateRef = useRef({
    editing,
    activePath,
    shortcutsOpen,
    newOpen,
    searchOpen,
    graphOpen,
    historyOpen,
    dataOpen,
    refactorOpen,
    basesOpen,
    canvasOpen,
    whiteboardOpen,
    timelineOpen,
    calendarOpen,
    kanbanOpen,
    themeEditorOpen,
    splitOpen: false,
    pageViewHidden: false,
  });
  // Something other than the page view fills <main>, hiding any split view.
  const pageViewHidden =
    basesOpen || canvasOpen || whiteboardOpen || timelineOpen || calendarOpen || kanbanOpen ||
    dataOpen || refactorOpen || graphOpen || (historyOpen && !!activePath) ||
    (themeEditorOpen && !themeLocked);
  stateRef.current = {
    editing,
    activePath,
    shortcutsOpen,
    newOpen,
    searchOpen,
    graphOpen,
    historyOpen,
    dataOpen,
    refactorOpen,
    basesOpen,
    canvasOpen,
    whiteboardOpen,
    timelineOpen,
    calendarOpen,
    kanbanOpen,
    themeEditorOpen,
    splitOpen: split.pane !== null,
    pageViewHidden,
  };

  const closeSplit = useCallback(() => {
    const saveIfDirty = splitEditorRef.current?.saveIfDirty;
    if (saveIfDirty) {
      void saveIfDirty().then((ok) => {
        if (ok) split.close();
      });
      return;
    }
    split.close();
  }, [split.close]);

  // Stable, so tree rows and wiki links that offer "Open in split view" do
  // not re-render with every change to the app's state.
  const openInSplitRef = useRef<(path: string) => void>(() => {});
  openInSplitRef.current = (path: string) => {
    // With no page in the main pane there is nothing to show it beside.
    if (!activePath || !canOpenInSplit(path)) {
      navigate(path);
      return;
    }
    const openNow = () => {
      closeAllViews();
      split.open(path);
      recordVisit(path);
    };
    const saveIfDirty = splitEditorRef.current?.saveIfDirty;
    if (saveIfDirty && split.pane && split.pane.path !== path) {
      void saveIfDirty().then((ok) => {
        if (ok) openNow();
      });
      return;
    }
    openNow();
  };
  const openInSplit = useCallback((path: string) => openInSplitRef.current(path), []);

  useEffect(() => {
    dispatchPageChanged(activePath);
  }, [activePath]);

  useEffect(() => {
    if (typeof document === "undefined") return;
    document.title = formatDocumentTitle(activePath, branding.name);
  }, [activePath, branding.name]);

  const scheduleTreeReconcile = useCallback((delayMs = 800) => {
    if (treeReconcileTimerRef.current) {
      clearTimeout(treeReconcileTimerRef.current);
    }
    treeReconcileTimerRef.current = setTimeout(() => {
      treeReconcileTimerRef.current = null;
      setRefreshKey((k) => k + 1);
    }, delayMs);
  }, []);

  const refreshTree = useCallback((options?: { background?: boolean; reconcile?: boolean }) => {
    if (options?.background) {
      // Background refreshes may skip the refreshKey bump that normally clears this cache.
      invalidatePagePreview();
      const now = Date.now();
      lastLocalTreeMutationAtRef.current = now;
      if (options.reconcile === false) {
        suppressTreeEventsUntilRef.current = now + 1_000;
        return;
      }
      scheduleTreeReconcile();
      return;
    }
    setRefreshKey((k) => k + 1);
  }, [scheduleTreeReconcile]);

  useEffect(() => {
    return () => {
      if (treeReconcileTimerRef.current) {
        clearTimeout(treeReconcileTimerRef.current);
      }
    };
  }, []);

  // Prevent browser from navigating to a file:// URL when OS files are
  // dropped anywhere on the page.  react-dnd's HTML5Backend (inside
  // react-arborist) may set dropEffect='none' for unrecognised drag types
  // which suppresses the drop event; re-asserting 'copy' here (after
  // react-dnd's bubble-phase handler) restores the expected behaviour.
  useEffect(() => {
    const onDragOver = (e: DragEvent) => {
      if (e.dataTransfer?.types?.includes("Files")) {
        e.preventDefault();
        e.dataTransfer.dropEffect = "copy";
      }
    };
    const onDrop = (e: DragEvent) => {
      if (e.dataTransfer?.types?.includes("Files")) {
        e.preventDefault();
      }
    };
    window.addEventListener("dragover", onDragOver);
    window.addEventListener("drop", onDrop);
    return () => {
      window.removeEventListener("dragover", onDragOver);
      window.removeEventListener("drop", onDrop);
    };
  }, []);

  useEffect(() => {
    // A tree request issued before a space switch can resolve after it.
    // Without the epoch check the old space's tree would render under the new
    // one, and clicking any node would 404.
    const epoch = getSpaceEpoch();
    api
      .tree("/")
      .then((t) => {
        if (getSpaceEpoch() === epoch) setTree(t);
      })
      .catch(() => {
        if (getSpaceEpoch() === epoch) setTree(null);
      })
      .finally(() => {
        if (getSpaceEpoch() === epoch) setTreeLoading(false);
      });
  }, [refreshKey, spaceKey]);

  useEffect(() => {
    void refreshPublishedPages();
  }, [refreshKey, spaceKey, refreshPublishedPages]);

  useEffect(() => {
    if (!tree || !uiConfigLoaded || activePath) return;
    if (!shouldApplyStartPage(activePath, hasDeepLinkPath())) return;
    if (resolvedStartPage.mode === "dashboard") {
      setActivePath(resolveDashboardPath(tree));
      return;
    }
    if (resolvedStartPage.mode === "path") {
      setActivePath(resolvedStartPage.path);
    }
  }, [tree, uiConfigLoaded, activePath, resolvedStartPage]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented) return;
      if (isBareHelpKey(e)) {
        e.preventDefault();
        setShortcutsOpen(true);
        return;
      }
      const action = matchBoundAction(e, bindings);
      if (!action) return;

      const state = stateRef.current;
      switch (action) {
        case "search":
          e.preventDefault();
          setSearchOpen((v) => !v);
          break;
        case "new_page":
          if (!features.edit) return;
          e.preventDefault();
          setNewFolder(undefined);
          setNewOpen(true);
          break;
        case "toggle_editor": {
          if (!features.edit) return;
          const { activePath, graphOpen, historyOpen, dataOpen, refactorOpen, themeEditorOpen } = state;
          if (!activePath || graphOpen || historyOpen || dataOpen || refactorOpen || themeEditorOpen) return;
          e.preventDefault();
          setEditing((v) => !v);
          break;
        }
        case "save":
          if (!state.editing) return;
          e.preventDefault();
          editorRef.current?.save().catch(() => {});
          break;
        case "toggle_mode":
          if (!state.editing) return;
          e.preventDefault();
          editorRef.current?.toggleMode?.();
          break;
        case "toggle_sidebar":
          e.preventDefault();
          toggleSidebar(!sidebarOpen);
          break;
        case "graph": {
          if (!features.graph) return;
          e.preventDefault();
          const next = !state.graphOpen;
          closeAllViews();
          setGraphOpen(next);
          break;
        }
        case "toggle_bases": {
          if (!features.bases) return;
          e.preventDefault();
          const next = !state.basesOpen;
          closeAllViews();
          setBasesOpen(next);
          break;
        }
        case "toggle_timeline": {
          if (!features.timeline) return;
          e.preventDefault();
          const next = !state.timelineOpen;
          closeAllViews();
          setTimelineOpen(next);
          break;
        }
        case "toggle_kanban": {
          if (!features.kanban) return;
          e.preventDefault();
          const next = !state.kanbanOpen;
          closeAllViews();
          setKanbanOpen(next);
          break;
        }
        case "toggle_split_view":
          if (state.splitOpen && !state.pageViewHidden) closeSplit();
          else if (state.splitOpen) closeAllViews();
          else if (canOpenInSplit(state.activePath)) openInSplit(state.activePath);
          else return;
          e.preventDefault();
          break;
        case "shortcuts_help":
          e.preventDefault();
          setShortcutsOpen((v) => !v);
          break;
        case "undo":
          if (state.editing) return;
          e.preventDefault();
          undoFileOp()
            .then((msg) => {
              if (msg) setRefreshKey((k) => k + 1);
            })
            .catch(() => {});
          break;
        case "focus_tree_filter":
          e.preventDefault();
          treeFilterRef.current?.focus();
          treeFilterRef.current?.select();
          break;
        case "close_overlay": {
          const overlay = resolveOverlayDismiss(stateRef.current);
          if (!overlay) return;
          e.preventDefault();
          switch (overlay) {
            case "shortcuts":
              setShortcutsOpen(false);
              break;
            case "new":
              setNewOpen(false);
              break;
            case "search":
              setSearchOpen(false);
              break;
            case "graph":
              setGraphOpen(false);
              break;
            case "history":
              setHistoryOpen(false);
              break;
            case "data":
              setDataOpen(false);
              break;
            case "refactor":
              setRefactorOpen(false);
              break;
            case "bases":
              setBasesOpen(false);
              break;
            case "canvas":
              setCanvasOpen(false);
              break;
            case "whiteboard":
              setWhiteboardOpen(false);
              break;
            case "timeline":
              setTimelineOpen(false);
              break;
            case "calendar":
              setCalendarOpen(false);
              break;
            case "kanban":
              setKanbanOpen(false);
              break;
            case "themeEditor":
              setThemeEditorOpen(false);
              break;
          }
          break;
        }
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [bindings, closeAllViews, closeSplit, features, openInSplit, sidebarOpen, toggleSidebar]);

const handleSpaceSwitch = useCallback(() => {
    setActivePath(null);
    setEditing(false);
    setGraphOpen(false);
    setHistoryOpen(false);
    setDataOpen(false);
    setBasesOpen(false);
    setCanvasOpen(false);
    setTimelineOpen(false);
    setCalendarOpen(false);
    setKanbanOpen(false);
    setSpaceKey((k) => k + 1);
    setRefreshKey((k) => k + 1);
  }, []);

  useEffect(() => {
    const es = new EventSource(sseUrl());
    const bump = () => {
      invalidatePagePreview();
      const now = Date.now();
      if (now < suppressTreeEventsUntilRef.current) return;
      if (shouldRefreshTreeImmediately({
        now,
        lastLocalMutationAt: lastLocalTreeMutationAtRef.current,
        suppressWindowMs: 1_000,
      })) {
        setRefreshKey((k) => k + 1);
        return;
      }
      scheduleTreeReconcile();
    };
    const events = ["write", "delete", "bulk", "comment.add", "comment.delete"];
    events.forEach((name) => es.addEventListener(name, bump));
    es.onerror = () => {};
    return () => {
      events.forEach((name) => es.removeEventListener(name, bump));
      es.close();
    };
  }, [scheduleTreeReconcile, spaceKey]);

  // Reconcile the space against the server exactly once: learn the primary
  // name, drop a remembered space that no longer exists, and migrate URLs
  // written in the superseded /page/{space}/{path} form.
  useEffect(() => {
    let cancelled = false;
    api
      .listSpaces()
      .then((res) => {
        if (cancelled) return;
        const names = res.spaces.map((s) => s.name);
        if (names.length === 0) return;
        const primary = names[0];
        setPrimarySpace(primary);
        migrateSpaceScopedKeys(primary);

        const legacy = parseLegacySpaceLocation(entryPathname, names, primary);
        if (legacy?.space) {
          setCurrentSpace(legacy.space);
          setActivePath(legacy.path);
          // Rewrite in place: the old-form URL already owns this history slot.
          window.history.replaceState(
            null,
            "",
            buildSpaceLocation(legacy.space, legacy.path, primary) +
              preservedUrlSuffix(window.location.search, window.location.hash, true),
          );
          setSpaceKey((k) => k + 1);
          setRefreshKey((k) => k + 1);
          return;
        }

        const current = getCurrentSpace();
        // Only discard a stale preference. An explicit URL must never
        // redirect a missing or inaccessible page into the primary space.
        if (current && current !== entryLocation.space && !names.includes(current)) {
          // The remembered space was deleted or renamed. Without this every
          // request would 404 against a space that is not there.
          setCurrentSpace(null);
          setRefreshKey((k) => k + 1);
        }
        setSpaceKey((k) => k + 1);
      })
      .catch(() => {})
      .finally(() => {
        if (!cancelled) setSpaceReady(true);
      });
    return () => {
      cancelled = true;
    };
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const isCloudMode = typeof window !== "undefined" && (window as any).__kiwi_cloud_mode__;
  const isDemoMode = Boolean(getHostConfig().demo);
  const fromPopState = useRef(false);
  const didInitialUrlSync = useRef(false);

  useEffect(() => {
    if (!uiConfigLoaded) return;
    const initialView = getHostConfig().demo?.initialView;
    if (!initialView) return;
    closeAllViews();
    switch (initialView) {
      case "graph":
        setGraphOpen(true);
        break;
      case "kanban":
        setKanbanOpen(true);
        break;
      case "bases":
        setBasesOpen(true);
        break;
      case "timeline":
        setTimelineOpen(true);
        break;
      case "calendar":
        setCalendarOpen(true);
        break;
      case "canvas":
        setCanvasOpen(true);
        break;
      case "whiteboard":
        setWhiteboardOpen(true);
        break;
      case "data":
        setDataOpen(true);
        break;
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [uiConfigLoaded]);

  useEffect(() => {
    if (isCloudMode || isDemoMode) return;
    // Never write a URL before the space topology is known. The entry URL may
    // still be in the superseded /page/{space}/{path} form, and rewriting it
    // first would destroy the evidence needed to migrate it.
    if (!spaceReady) return;

    const space = getCurrentSpace();
    const wasPop = fromPopState.current;
    fromPopState.current = false;

    // Whether this is a normalisation or a navigation is decided by *what* is
    // being shown, not by how long /api/spaces took. Counting files to list
    // spaces is slow enough that a user can switch spaces before it returns,
    // and treating that first write as a normalisation would replace the entry
    // they navigated from and break the back button.
    const isEntry = !didInitialUrlSync.current;
    didInitialUrlSync.current = true;
    const showingEntry =
      isEntry && activePath === entryLocation.path && space === (entryLocation.space ?? null);

    const write = planHistoryWrite({
      space,
      path: activePath,
      primary: getPrimarySpace(),
      location: window.location,
      normalising: wasPop || showingEntry,
    });
    if (write.kind === "replace") window.history.replaceState(null, "", write.url);
    else if (write.kind === "push") window.history.pushState(null, "", write.url);
  }, [activePath, spaceKey, spaceReady, isCloudMode, isDemoMode]);

  useEffect(() => {
    if (isCloudMode || isDemoMode) return;
    const onPopState = () => {
      const { space, path } = parseSpaceLocation(window.location.pathname);
      fromPopState.current = true;

      // A history entry can belong to a different space than the one on
      // screen. Switch first, so the page that follows is read from the space
      // its URL names rather than resolved against the current one.
      const target = spaceForLocation(space, getPrimarySpace());
      if (target !== getCurrentSpace()) {
        setCurrentSpace(target);
        setSpaceKey((k) => k + 1);
        setRefreshKey((k) => k + 1);
      }

      setActivePath(path);
      setEditing(false);
      setGraphOpen(false);
      setHistoryOpen(false);
      setDataOpen(false);
      setBasesOpen(false);
      setCanvasOpen(false);
      setTimelineOpen(false);
      setCalendarOpen(false);
      setKanbanOpen(false);
      setThemeEditorOpen(false);
    };
    window.addEventListener("popstate", onPopState);
    return () => window.removeEventListener("popstate", onPopState);
  }, [isCloudMode, isDemoMode]);

  function revealInTree(path: string | null) {
    if (!path) return;
    setSidebarOpen(true);
    setTreeRevealRequest((prev) => ({ path, nonce: (prev?.nonce ?? 0) + 1 }));
  }

  function searchTag(tag: string) {
    setSearchQuery(`tag:${tag}`);
    setSearchOpen(true);
  }

  function navigate(path: string) {
    if (!path) {
      setActivePath(null);
      if (isMobile) setSidebarOpen(false);
      return;
    }
    if (isCanvasFile(path)) {
      closeAllViews();
      setInitialCanvasPath(path);
      setCanvasOpen(true);
      if (isMobile) setSidebarOpen(false);
      return;
    }
    if (isExcalidrawFile(path)) {
      closeAllViews();
      setInitialWhiteboardPath(path);
      setWhiteboardOpen(true);
      if (isMobile) setSidebarOpen(false);
      return;
    }
    if (!isMarkdown(path)) {
      const target = folderPage(tree, path);
      if (target) {
        setActivePath(target);
        setEditing(false);
        recordVisit(target);
        if (isMobile) setSidebarOpen(false);
      }
      return;
    }
    setActivePath(path);
    setEditing(false);
    setGraphOpen(false);
    setHistoryOpen(false);
    setDataOpen(false);
    setBasesOpen(false);
    setCanvasOpen(false);
    setWhiteboardOpen(false);
    setTimelineOpen(false);
    setCalendarOpen(false);
    setKanbanOpen(false);
    setThemeEditorOpen(false);
    recordVisit(path);
    if (isMobile) setSidebarOpen(false);
  }

  /** Navigation inside the split view's secondary pane. */
  function navigateSplit(path: string) {
    // The pane has no start page of its own; going home from it closes it.
    if (!path) {
      closeSplit();
      return;
    }
    const target = isMarkdown(path) ? path : folderPage(tree, path);
    if (!target) return;
    if (!canOpenInSplit(target)) {
      navigate(target);
      return;
    }
    const go = () => {
      split.navigate(target);
      recordVisit(target);
    };
    const saveIfDirty = splitEditorRef.current?.saveIfDirty;
    if (saveIfDirty && split.pane && split.pane.path !== target) {
      void saveIfDirty().then((ok) => {
        if (ok) go();
      });
      return;
    }
    go();
  }

  useEffect(() => {
    if (isMobile) setSidebarOpen(false);
  }, [isMobile]);

  const pane = split.pane;
  const splitPane = pane && !isMobile ? (
    <KiwiSplitPane
      path={pane.path}
      version={pane.version}
      tree={tree}
      refreshKey={refreshKey}
      bindings={bindings}
      editorRef={splitEditorRef}
      onNavigate={navigateSplit}
      onClose={split.close}
      onSaved={() => setRefreshKey((k) => k + 1)}
      onDeleted={() => {
        if (activePath === pane.path) setActivePath(null);
        split.close();
        setRefreshKey((k) => k + 1);
      }}
      onDuplicated={(p) => {
        setRefreshKey((k) => k + 1);
        navigateSplit(p);
      }}
      onMoved={(p) => {
        if (activePath === pane.path) navigate(p);
        setRefreshKey((k) => k + 1);
        navigateSplit(p);
      }}
      onRevealInTree={() => revealInTree(pane.path)}
      onToggleStar={() => toggleStar(pane.path)}
      isStarred={isStarred(pane.path)}
      onTogglePin={() => togglePin(pane.path)}
      isPinned={isPinned(pane.path)}
      onTagClick={searchTag}
      onPublishedChanged={refreshPublishedPages}
      editorModePref={prefs.default_view}
      onEditorModeChange={(mode) => updatePreferences({ default_view: viewFromEditorMode(mode) })}
      vimPref={prefs.vim_mode}
      onVimChange={(on) => updatePreferences({ vim_mode: on })}
    />
  ) : null;

  const atStartPage =
    !activePath &&
    uiConfigLoaded &&
    !treeLoading &&
    shouldApplyStartPage(activePath, hasDeepLinkPath());
  const showWelcomeStart = atStartPage && resolvedStartPage.mode === "welcome";
  const showRecentStart = atStartPage && resolvedStartPage.mode === "recent";

  return (
    <TooltipProvider delayDuration={250}>
      <OpenInSplitContext.Provider value={isMobile ? null : openInSplit}>
      <KanbanDragProvider>
        <div className="h-full flex flex-col bg-background text-foreground">
        {/* ── Header: full-width app bar ── */}
        <header className="h-12 shrink-0 border-b border-border bg-card flex items-center px-3 gap-2">
          {/* Left zone: sidebar toggle + logo + space */}
          <div className="flex items-center gap-2 min-w-0">
            <ToolbarButton
              onClick={() => toggleSidebar(!sidebarOpen)}
              label={sidebarOpen ? "Collapse sidebar" : "Expand sidebar"}
            >
              {sidebarOpen
                ? <PanelLeftClose className="h-4 w-4" />
                : <PanelLeftOpen className="h-4 w-4" />}
            </ToolbarButton>
            <div className="flex items-center gap-2">
              <img src={branding.logoUrl} alt={branding.name} className="h-7 w-7 shrink-0" />
              <span className="font-semibold text-sm hidden sm:inline">{branding.name}</span>
            </div>
          </div>

          {/* Center zone: search bar */}
          <div className="flex-1 flex justify-center px-2 sm:px-4">
            <button
              type="button"
              onClick={() => setSearchOpen(true)}
              className="flex items-center gap-2 px-3 py-1.5 rounded-md border border-border bg-background hover:bg-accent text-muted-foreground text-sm transition-colors w-full max-w-md"
            >
              <SearchIcon className="h-3.5 w-3.5 shrink-0" />
              <span className="flex-1 text-left truncate hidden sm:inline">Search pages…</span>
              <kbd className="text-[10px] bg-muted px-1.5 py-0.5 rounded font-mono hidden sm:inline">
                {formatChordDisplay(bindings.search)}
              </kbd>
            </button>
          </div>

          {/* Right zone: actions */}
          <div className="flex items-center gap-0.5">
            {features.edit && (
            <ToolbarButton onClick={() => { setNewFolder(undefined); setNewOpen(true); }} label={`New page (${formatChordDisplay(bindings.new_page)})`}>
              <Plus className="h-4 w-4" />
            </ToolbarButton>
            )}
            <BuiltinToolbarViews
              views={toolbarViews}
              onToggle={(id) => {
                const wasOpen = {
                  graph: graphOpen,
                  bases: basesOpen,
                  canvas: canvasOpen,
                  whiteboard: whiteboardOpen,
                  timeline: timelineOpen,
                  calendar: calendarOpen,
                  kanban: kanbanOpen,
                  data: dataOpen,
                }[id];
                closeAllViews();
                switch (id) {
                  case "graph":
                    setGraphOpen(!wasOpen);
                    break;
                  case "bases":
                    setBasesOpen(!wasOpen);
                    break;
                  case "canvas":
                    setCanvasOpen(!wasOpen);
                    break;
                  case "whiteboard":
                    setWhiteboardOpen(!wasOpen);
                    break;
                  case "timeline":
                    setTimelineOpen(!wasOpen);
                    break;
                  case "calendar":
                    setCalendarOpen(!wasOpen);
                    break;
                  case "kanban":
                    setKanbanOpen(!wasOpen);
                    break;
                  case "data":
                    setDataOpen(!wasOpen);
                    break;
                }
              }}
            />
            <HostToolbarActions />
            <ToolbarButton onClick={() => setShortcutsOpen(true)} label="Keyboard shortcuts">
              <HelpCircle className="h-4 w-4" />
            </ToolbarButton>
            {!themeLocked && (
              <>
                <ToolbarButton
                  onClick={() => {
                    const wasOpen = themeEditorOpen;
                    closeAllViews();
                    setThemeEditorOpen(!wasOpen);
                  }}
                  label="Theme editor"
                >
                  <Palette className="h-4 w-4" />
                </ToolbarButton>
                <ToolbarButton onClick={toggleTheme} label={theme === "dark" ? "Light mode" : "Dark mode"}>
                  {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
                </ToolbarButton>
              </>
            )}
          </div>
        </header>

        {/* ── Body: sidebar + content ── */}
        <div className="flex-1 flex overflow-hidden relative">
          {/* Mobile backdrop */}
          {isMobile && sidebarOpen && (
            <div
              className="absolute inset-0 z-20 bg-black/50 backdrop-blur-sm"
              onClick={() => setSidebarOpen(false)}
            />
          )}

          {/* Sidebar */}
          <AppSidebar
            activePath={activePath}
            isMobile={isMobile}
            sidebarOpen={sidebarOpen}
            sidebarWidth={sidebarWidth}
            resizing={resizing}
            treeRef={treeRef}
            treeFilterRef={treeFilterRef}
            treeFilter={treeFilter}
            treeRevealRequest={treeRevealRequest}
            treeSortMode={treeSortMode}
            refreshKey={refreshKey}
            kanbanOpen={kanbanOpen}
            sidebarConfig={uiConfig.sidebar}
            starred={starred}
            pinned={pinned}
            recent={recent}
            onSpaceSwitch={handleSpaceSwitch}
            onNavigate={navigate}
            onToggleStar={toggleStar}
            onTogglePin={togglePin}
            onCreatePage={(folder) => {
              setNewFolder(folder);
              setNewOpen(true);
            }}
            onTreeFilterChange={setTreeFilter}
            onTreeSortModeChange={setTreeSortMode}
            onActivePathChange={setActivePath}
            onTreeRefresh={refreshTree}
            onOpenRefactor={() => {
              closeAllViews();
              setRefactorOpen(true);
            }}
          />

          {/* Sidebar resize handle (desktop only) */}
          {sidebarOpen && !isMobile && (
            <div
              className="kiwi-resize-handle w-1 cursor-col-resize hover:bg-primary/30 active:bg-primary/50 transition-colors shrink-0 relative z-10"
              onMouseDown={(e) => {
                e.preventDefault();
                resizing.current = true;
                const startX = e.clientX;
                const startW = sidebarWidth;
                let latestW = startW;
                const onMove = (ev: MouseEvent) => {
                  latestW = Math.max(200, Math.min(480, startW + ev.clientX - startX));
                  setSidebarWidth(latestW);
                };
                const onUp = () => {
                  resizing.current = false;
                  document.removeEventListener("mousemove", onMove);
                  document.removeEventListener("mouseup", onUp);
                  try { localStorage.setItem("kiwifs-sidebar-width", String(latestW)); } catch {}
                };
                document.addEventListener("mousemove", onMove);
                document.addEventListener("mouseup", onUp);
              }}
            />
          )}

          {/* Main content area */}
          <main className={`flex-1 relative ${basesOpen || canvasOpen || whiteboardOpen || timelineOpen || calendarOpen || kanbanOpen || dataOpen || graphOpen || themeEditorOpen ? "overflow-hidden" : "overflow-auto kiwi-scroll"}`}>
            {basesOpen ? (
              <KiwiBases
                onClose={() => setBasesOpen(false)}
                onNavigate={(p) => { setBasesOpen(false); navigate(p); }}
              />
            ) : canvasOpen ? (
              <KiwiCanvasScreen
                initialCanvasPath={initialCanvasPath}
                onClose={() => { setCanvasOpen(false); setInitialCanvasPath(null); }}
                onNavigate={(p) => { setCanvasOpen(false); setInitialCanvasPath(null); navigate(p); }}
                onTreeRefresh={() => setRefreshKey((k) => k + 1)}
              />
            ) : whiteboardOpen ? (
              <KiwiWhiteboardScreen
                initialPath={initialWhiteboardPath}
                onClose={() => { setWhiteboardOpen(false); setInitialWhiteboardPath(null); }}
                onNavigate={(p) => { setWhiteboardOpen(false); setInitialWhiteboardPath(null); navigate(p); }}
                onTreeRefresh={() => setRefreshKey((k) => k + 1)}
              />
            ) : timelineOpen ? (
              <KiwiTimeline
                onClose={() => setTimelineOpen(false)}
                onNavigate={(p) => { setTimelineOpen(false); navigate(p); }}
              />
            ) : calendarOpen ? (
              <KiwiCalendar
                compact={isMobile}
                onClose={() => setCalendarOpen(false)}
                onNavigate={(p) => { setCalendarOpen(false); navigate(p); }}
              />
            ) : kanbanOpen ? (
              <KiwiKanban
                onClose={() => setKanbanOpen(false)}
                onNavigate={(p) => { setKanbanOpen(false); navigate(p); }}
              />
            ) : dataOpen ? (
              <KiwiData onClose={() => setDataOpen(false)} />
            ) : refactorOpen ? (
              <KiwiRefactor
                onClose={() => setRefactorOpen(false)}
                onApplied={() => {
                  refreshTree({ reconcile: true });
                  setRefreshKey((k) => k + 1);
                }}
              />
            ) : graphOpen ? (
              <KiwiGraph
                tree={tree}
                activePath={activePath}
                onNavigate={(p) => {
                  setGraphOpen(false);
                  navigate(p);
                }}
                onClose={() => setGraphOpen(false)}
              />
            ) : historyOpen && activePath ? (
              <KiwiHistory
                path={activePath}
                onClose={() => setHistoryOpen(false)}
                onRestored={() => setRefreshKey((k) => k + 1)}
                onCompare={isMobile ? undefined : (version) => {
                  setHistoryOpen(false);
                  split.open(activePath, version);
                }}
              />
            ) : themeEditorOpen && !themeLocked ? (
              <KiwiThemeEditor
                activePreset={preset}
                presets={presets}
                presetErrors={presetErrors}
                onSelectPreset={setPreset}
                onClose={() => setThemeEditorOpen(false)}
                onPresetReset={() => setPreset(preset)}
              />
            ) : (
              <KiwiSplitLayout
                size={split.size}
                onResize={split.resize}
                secondary={splitPane}
                unavailable={split.pane !== null && isMobile}
                onCloseSplit={closeSplit}
              >
                {editing && activePath ? (
                  <KiwiEditor
                    path={activePath}
                    tree={tree}
                    saveRef={editorRef}
                    editorModePref={prefs.default_view}
                    onEditorModeChange={(mode) =>
                      updatePreferences({ default_view: viewFromEditorMode(mode) })
                    }
                    vimPref={prefs.vim_mode}
                    onVimChange={(on) => updatePreferences({ vim_mode: on })}
                    onClose={() => setEditing(false)}
                    onNavigate={navigate}
                    onSaved={() => {
                      setEditing(false);
                      setRefreshKey((k) => k + 1);
                    }}
                  />
                ) : activePath ? (
                  <KiwiPage
                    path={activePath}
                    tree={tree}
                    onNavigate={navigate}
                    onEdit={features.edit ? () => setEditing(true) : undefined}
                    onHistory={features.history ? () => setHistoryOpen(true) : undefined}
                    onRevealInTree={() => revealInTree(activePath)}
                    onToggleStar={() => toggleStar(activePath)}
                    isStarred={isStarred(activePath)}
                    onTogglePin={() => togglePin(activePath)}
                    isPinned={isPinned(activePath)}
                    onDeleted={() => {
                      if (split.pane?.path === activePath) {
                        splitEditorRef.current?.discard?.();
                        split.close();
                      }
                      setActivePath(null);
                      setRefreshKey((k) => k + 1);
                    }}
                    onDuplicated={(p) => {
                      setRefreshKey((k) => k + 1);
                      navigate(p);
                    }}
                    onMoved={(p) => {
                      if (split.pane?.path === activePath) {
                        splitEditorRef.current?.discard?.();
                        if (canOpenInSplit(p)) split.navigate(p);
                        else split.close();
                      }
                      setRefreshKey((k) => k + 1);
                      navigate(p);
                    }}
                    onTagClick={searchTag}
                    refreshKey={refreshKey}
                    onPublishedChanged={refreshPublishedPages}
                  />
                ) : treeLoading || !uiConfigLoaded ? (
                  <div className="flex h-full items-center justify-center">
                    <div className="h-6 w-6 animate-spin rounded-full border-2 border-primary border-t-transparent" />
                  </div>
                ) : showRecentStart ? (
                  <KiwiRecentStart
                    onOpen={(p) => navigate(p)}
                    onEdit={(p) => {
                      setActivePath(p);
                      setEditing(true);
                    }}
                  />
                ) : showWelcomeStart ? (
                  <WelcomeScreen
                    branding={branding}
                    bindings={bindings}
                    onNewPage={features.edit ? () => { setNewFolder(undefined); setNewOpen(true); } : undefined}
                    onSearch={() => setSearchOpen(true)}
                    onGraph={features.graph ? () => setGraphOpen(true) : undefined}
                    onData={features.data_sources ? () => setDataOpen(true) : undefined}
                    onBases={features.bases ? () => setBasesOpen(true) : undefined}
                    onTimeline={features.timeline ? () => setTimelineOpen(true) : undefined}
                  />
                ) : (
                  <div className="flex h-full items-center justify-center">
                    <div className="h-6 w-6 animate-spin rounded-full border-2 border-primary border-t-transparent" />
                  </div>
                )}
              </KiwiSplitLayout>
            )}
          </main>
        </div>
        </div>
      </KanbanDragProvider>
      </OpenInSplitContext.Provider>

      {/* Modals */}
      <KiwiSearch
        open={searchOpen}
        onOpenChange={(open) => {
          setSearchOpen(open);
          if (!open) setSearchQuery(undefined);
        }}
        onSelect={(p) => navigate(p)}
        tree={tree}
        initialQuery={searchQuery}
      />
      <NewPageDialog
        open={newOpen}
        onOpenChange={setNewOpen}
        defaultFolder={newFolder}
        onCreated={(p) => {
          setNewOpen(false);
          setRefreshKey((k) => k + 1);
          setActivePath(p);
          setEditing(true);
        }}
      />
      <KeyboardShortcuts
        open={shortcutsOpen}
        onOpenChange={setShortcutsOpen}
        bindings={bindings}
        conflicts={conflicts}
      />
    </TooltipProvider>
  );
}

/* ── Welcome Screen ── */

function WelcomeScreen({
  branding,
  bindings,
  onNewPage,
  onSearch,
  onData,
}: {
  branding: { name: string; logoUrl: string; welcomeTitle: string; welcomeMessage: string; hasCustomLogo: boolean };
  bindings: Record<KeybindingAction, string>;
  onNewPage?: () => void;
  onSearch: () => void;
  onGraph?: () => void;
  onData?: () => void;
  onBases?: () => void;
  onTimeline?: () => void;
}) {
  return (
    <div className="grid place-items-center h-full text-muted-foreground">
      <div className="text-center max-w-md">
        {branding.hasCustomLogo ? (
          <img src={branding.logoUrl} alt={branding.name} className="h-24 mx-auto mb-4 object-contain" />
        ) : (
          <img src="/kiwi-mascot.png" alt={branding.name} className="h-24 mx-auto mb-4" />
        )}
        <div className="text-2xl font-semibold mb-2 text-foreground">
          {branding.welcomeTitle}
        </div>
        <div className="text-sm mb-6">
          {branding.welcomeMessage}
        </div>
        <div className="flex flex-col gap-2 items-center">
          {onNewPage && (
          <Button onClick={onNewPage} className="gap-2">
            <Plus className="h-4 w-4" />
            Create your first page
          </Button>
          )}
          <Button variant="outline" onClick={onSearch} className="gap-2">
            <SearchIcon className="h-4 w-4" />
            Search pages
            <kbd className="ml-1 text-[10px] bg-muted px-1.5 py-0.5 rounded font-mono">
              {formatChordDisplay(bindings.search)}
            </kbd>
          </Button>
          {onData && (
            <Button variant="ghost" onClick={onData} className="gap-2 text-muted-foreground">
              <Database className="h-4 w-4" />
              Import from a source
            </Button>
          )}
        </div>
        <div className="mt-8 text-xs space-y-1">
          <div><kbd className="bg-muted px-1.5 py-0.5 rounded font-mono">{formatChordDisplay(bindings.new_page)}</kbd> New page</div>
          <div><kbd className="bg-muted px-1.5 py-0.5 rounded font-mono">{formatChordDisplay(bindings.toggle_editor)}</kbd> Toggle editor</div>
          <div><kbd className="bg-muted px-1.5 py-0.5 rounded font-mono">{formatChordDisplay(bindings.shortcuts_help)}</kbd> Keyboard shortcuts</div>
        </div>
      </div>
    </div>
  );
}

/* ── Built-in toolbar view buttons ── */

const BUILTIN_TOOLBAR_BUTTONS: Record<
  ToolbarBuiltinViewId,
  { label: string; Icon: typeof Network }
> = {
  graph: { label: "Knowledge graph", Icon: Network },
  bases: { label: "Bases", Icon: LayoutGrid },
  canvas: { label: "Canvas", Icon: Presentation },
  whiteboard: { label: "Whiteboard", Icon: PenTool },
  timeline: { label: "Timeline", Icon: Clock4 },
  calendar: { label: "Calendar", Icon: CalendarDays },
  kanban: { label: "Kanban", Icon: Columns3 },
  data: { label: "Data sources", Icon: Database },
};

function BuiltinToolbarViews({
  views,
  onToggle,
}: {
  views: ToolbarBuiltinViewId[];
  onToggle: (id: ToolbarBuiltinViewId) => void;
}) {
  return (
    <>
      {views.map((id) => {
        const { label, Icon } = BUILTIN_TOOLBAR_BUTTONS[id];
        return (
          <ToolbarButton
            key={id}
            onClick={() => onToggle(id)}
            label={label}
          >
            <Icon className="h-4 w-4" />
          </ToolbarButton>
        );
      })}
    </>
  );
}

/* ── Toolbar Button ── */

function ToolbarButton({
  children,
  label,
  onClick,
  disabled,
}: {
  children: React.ReactNode;
  label: string;
  onClick: () => void;
  disabled?: boolean;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          className="h-8 w-8"
          aria-label={label}
          onClick={onClick}
          disabled={disabled}
        >
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent side="bottom">{label}</TooltipContent>
    </Tooltip>
  );
}

/* ── Helpers ── */

function findFolder(t: TreeEntry | null, path: string): TreeEntry | null {
  if (!t) return null;
  const clean = path.replace(/\/+$/, "");
  for (const c of t.children || []) {
    const cp = c.path.replace(/\/+$/, "");
    if (c.isDir && cp === clean) return c;
    if (c.isDir && clean.startsWith(cp + "/")) {
      const inner = findFolder(c, path);
      if (inner) return inner;
    }
  }
  return null;
}

/** The page a folder link opens: its index, else its first page. */
function folderPage(t: TreeEntry | null, path: string): string | null {
  const folder = findFolder(t, path);
  return folder ? firstMarkdown(folder) : `${path}/index.md`;
}

function firstMarkdown(t: TreeEntry): string | null {
  const children = t.children || [];
  const idx = children.find(
    (c) => !c.isDir && c.name.toLowerCase() === "index.md",
  );
  if (idx) return idx.path;
  for (const c of children) {
    if (!c.isDir && c.path.toLowerCase().endsWith(".md")) return c.path;
  }
  for (const c of children) {
    if (c.isDir) {
      const r = firstMarkdown(c);
      if (r) return r;
    }
  }
  return null;
}
