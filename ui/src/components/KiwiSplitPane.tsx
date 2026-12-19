import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { Columns2, History, X } from "lucide-react";
import { api, type TreeEntry, type Version } from "@kw/lib/api";
import type { EditorMode } from "@kw/lib/editorMode";
import { formatChordDisplay, matchBoundAction, type KeybindingAction } from "@kw/lib/kiwiKeybindings";
import { clearPageScope, enterPageScope, leavePageScope, SPLIT_PAGE_SCOPE } from "@kw/lib/pageScope";
import { titleize } from "@kw/lib/paths";
import { SPLIT_MAX_SIZE, SPLIT_MIN_SIZE } from "@kw/lib/splitView";
import { useUIConfigStore } from "@kw/lib/uiConfigStore";
import { Button } from "@kw/components/ui/button";
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@kw/components/ui/resizable";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kw/components/ui/tooltip";
import { KiwiEditor, type SaveHandle } from "./KiwiEditor";
import { relativeVersionDate } from "./KiwiHistory";
import { KiwiPage } from "./KiwiPage";
import { PageSkeleton } from "./PageSkeleton";

const PRIMARY_PANEL = "kiwi-split-primary";
const SECONDARY_PANEL = "kiwi-split-secondary";

/**
 * The main pane and, when one is open, the secondary pane beside it.
 *
 * The main pane is always the group's first panel, so opening or closing the
 * split never remounts it: an editor open there keeps its unsaved changes.
 */
export function KiwiSplitLayout({
  children,
  secondary,
  size,
  onResize,
  unavailable = false,
  onCloseSplit,
}: {
  children: ReactNode;
  /** The secondary pane, or null for a single pane. */
  secondary: ReactNode | null;
  /** Width of the secondary pane, as a percentage. */
  size: number;
  onResize: (size: number) => void;
  /** A split is open but the screen is too narrow to show it. */
  unavailable?: boolean;
  onCloseSplit?: () => void;
}) {
  return (
    <div className="flex h-full flex-col">
      {unavailable && (
        <div role="status" className="flex shrink-0 items-center gap-2 border-b border-border bg-muted/50 px-4 py-1.5 text-xs text-muted-foreground">
          <Columns2 className="h-3.5 w-3.5 shrink-0" />
          <span className="flex-1">Split view is not available on small screens.</span>
          {onCloseSplit && (
            <Button variant="ghost" size="sm" className="h-7 text-xs" onClick={onCloseSplit}>
              Close split view
            </Button>
          )}
        </div>
      )}
      <div className="min-h-0 flex-1">
        <ResizablePanelGroup
          orientation="horizontal"
          className={secondary ? "kiwi-split-active" : undefined}
          onLayoutChanged={(layout, meta) => {
            const next = (meta.requestedLayout ?? layout)[SECONDARY_PANEL];
            if (meta.isUserInteraction && next != null) onResize(next);
          }}
        >
          <ResizablePanel id={PRIMARY_PANEL} minSize={`${SPLIT_MIN_SIZE}%`} className="kiwi-scroll">
            {children}
          </ResizablePanel>
          {secondary && (
            <>
              <ResizableHandle withHandle className="kiwi-split-handle" />
              <SecondaryPanel size={size}>{secondary}</SecondaryPanel>
            </>
          )}
        </ResizablePanelGroup>
      </div>
    </div>
  );
}

/**
 * Opens at the remembered width, which double-clicking the handle returns to.
 * Captured once: a default size that followed every drag would make the panel
 * re-register with the group each time.
 */
function SecondaryPanel({ size, children }: { size: number; children: ReactNode }) {
  const [openingSize] = useState(size);

  return (
    <ResizablePanel
      id={SECONDARY_PANEL}
      defaultSize={`${openingSize}%`}
      minSize={`${SPLIT_MIN_SIZE}%`}
      maxSize={`${SPLIT_MAX_SIZE}%`}
      className="kiwi-split-secondary"
    >
      {children}
    </ResizablePanel>
  );
}

type Props = {
  path: string;
  /** Show this revision read-only instead of the live page. */
  version?: string;
  tree: TreeEntry | null;
  refreshKey?: number;
  bindings: Record<KeybindingAction, string>;
  /** Show another page in this pane. */
  onNavigate: (path: string) => void;
  onClose: () => void;
  /** The pane's editor saved the page. */
  onSaved?: () => void;
  onDeleted?: () => void;
  onDuplicated?: (path: string) => void;
  onMoved?: (path: string) => void;
  onRevealInTree?: () => void;
  onToggleStar?: () => void;
  isStarred?: boolean;
  onTogglePin?: () => void;
  isPinned?: boolean;
  onTagClick?: (tag: string) => void;
  onPublishedChanged?: () => void;
  editorModePref?: "editor" | "source" | "live";
  onEditorModeChange?: (mode: EditorMode) => void;
  vimPref?: boolean;
  onVimChange?: (on: boolean) => void;
  editorRef?: React.MutableRefObject<SaveHandle | null>;
};

/**
 * The secondary pane of the split view: a page with its own breadcrumb, ToC,
 * editor and navigation, or a past revision of one shown read-only.
 *
 * Editor shortcuts (toggle editor, save, switch mode) act on this pane while
 * focus is inside it; clicking anywhere in the pane puts it there.
 */
export function KiwiSplitPane({
  path,
  version,
  tree,
  refreshKey,
  bindings,
  onNavigate,
  onClose,
  onSaved,
  onDeleted,
  onDuplicated,
  onMoved,
  onRevealInTree,
  onToggleStar,
  isStarred,
  onTogglePin,
  isPinned,
  onTagClick,
  onPublishedChanged,
  editorModePref,
  onEditorModeChange,
  vimPref,
  onVimChange,
  editorRef: externalEditorRef,
}: Props) {
  const editable = useUIConfigStore((s) => s.features.edit);
  const canEdit = editable && !version;
  // Keyed by path, so navigating the pane leaves the editor like the main pane does.
  const [editingPath, setEditingPath] = useState<string | null>(null);
  const editing = canEdit && editingPath === path;
  const localEditorRef = useRef<SaveHandle | null>(null);
  const editorRef = externalEditorRef ?? localEditorRef;

  useEffect(() => {
    return () => clearPageScope(SPLIT_PAGE_SCOPE);
  }, []);

  const handleClose = () => {
    if (editing && editorRef.current?.saveIfDirty) {
      void editorRef.current.saveIfDirty().then((ok) => {
        if (ok) onClose();
      });
      return;
    }
    onClose();
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.defaultPrevented) return;
    switch (matchBoundAction(e.nativeEvent, bindings)) {
      case "toggle_editor":
        if (!editable) return;
        // A revision is read-only, but the shortcut is still this pane's, not the main one's.
        e.preventDefault();
        if (canEdit) {
          if (editing && editorRef.current?.saveIfDirty) {
            void editorRef.current.saveIfDirty().then((ok) => {
              if (ok) setEditingPath(null);
            });
          } else {
            setEditingPath(editing ? null : path);
          }
        }
        break;
      case "save":
        if (!editing) return;
        e.preventDefault();
        editorRef.current?.save().catch(() => {});
        break;
      case "toggle_mode":
        if (!editing) return;
        e.preventDefault();
        editorRef.current?.toggleMode?.();
        break;
    }
  };

  return (
    <section
      aria-label="Split view"
      tabIndex={-1}
      onKeyDown={onKeyDown}
      className="kiwi-split-pane flex h-full flex-col outline-none"
    >
      <div className="flex h-9 shrink-0 items-center gap-2 border-b border-border bg-card px-3 text-xs text-muted-foreground">
        {version ? (
          <VersionLabel path={path} version={version} />
        ) : (
          <>
            <Columns2 className="h-3.5 w-3.5 shrink-0" />
            <span className="truncate">Split view</span>
          </>
        )}
        <div className="ml-auto flex shrink-0 items-center gap-1">
          {version && (
            <Button variant="ghost" size="sm" className="h-7 text-xs" onClick={() => onNavigate(path)}>
              Show current
            </Button>
          )}
          <Tooltip>
            <TooltipTrigger asChild>
              <Button variant="ghost" size="icon" className="h-7 w-7" aria-label="Close split view" onClick={handleClose}>
                <X className="h-3.5 w-3.5" />
              </Button>
            </TooltipTrigger>
            <TooltipContent side="bottom">
              Close split view ({formatChordDisplay(bindings.toggle_split_view)})
            </TooltipContent>
          </Tooltip>
        </div>
      </div>

      <div className="min-h-0 flex-1">
        {version ? (
          <VersionPage key={`${path}@${version}`} path={path} version={version} tree={tree} onNavigate={onNavigate} />
        ) : editing ? (
          <KiwiEditor
            path={path}
            tree={tree}
            saveRef={editorRef}
            flushOnUnmount
            editorModePref={editorModePref}
            onEditorModeChange={onEditorModeChange}
            vimPref={vimPref}
            onVimChange={onVimChange}
            onClose={() => setEditingPath(null)}
            onNavigate={onNavigate}
            onAutoSaved={() => onSaved?.()}
            onSaved={() => {
              setEditingPath(null);
              onSaved?.();
            }}
          />
        ) : (
          <KiwiPage
            path={path}
            scope={SPLIT_PAGE_SCOPE}
            tree={tree}
            onNavigate={onNavigate}
            onEdit={canEdit ? () => setEditingPath(path) : undefined}
            onRevealInTree={onRevealInTree}
            onToggleStar={onToggleStar}
            isStarred={isStarred}
            onTogglePin={onTogglePin}
            isPinned={isPinned}
            onDeleted={onDeleted}
            onDuplicated={onDuplicated}
            onMoved={onMoved}
            onTagClick={onTagClick}
            refreshKey={refreshKey}
            onPublishedChanged={onPublishedChanged}
          />
        )}
      </div>
    </section>
  );
}

function VersionLabel({ path, version }: { path: string; version: string }) {
  const [info, setInfo] = useState<Version | null>(null);

  useEffect(() => {
    let cancelled = false;
    setInfo(null);
    api
      .versions(path)
      .then((r) => {
        if (!cancelled) setInfo(r.versions.find((v) => v.hash === version) ?? null);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [path, version]);

  const detail = info ? [info.message, info.author].filter(Boolean).join(" · ") : undefined;
  return (
    <>
      <History className="h-3.5 w-3.5 shrink-0" />
      <span className="truncate" title={detail}>
        <span className="font-medium text-foreground">{titleize(path)}</span>
        {" at "}
        <code className="font-mono">{version.slice(0, 7)}</code>
        {info?.date && <> · {relativeVersionDate(info.date)}</>}
        {" · read-only"}
      </span>
    </>
  );
}

function VersionPage({
  path,
  version,
  tree,
  onNavigate,
}: {
  path: string;
  version: string;
  tree: TreeEntry | null;
  onNavigate: (path: string) => void;
}) {
  const [content, setContent] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [scopePane] = useState(() => ({}));

  // KiwiPage leaves page state to the host when it is handed its content.
  useLayoutEffect(() => {
    enterPageScope(scopePane, `${path}@${version}`, SPLIT_PAGE_SCOPE);
    return () => leavePageScope(scopePane, SPLIT_PAGE_SCOPE);
  }, [path, version, scopePane]);

  useEffect(() => {
    let cancelled = false;
    api
      .readVersion(path, version)
      .then((text) => {
        if (!cancelled) setContent(text);
      })
      .catch((e) => {
        if (!cancelled) setError(String(e));
      });
    return () => {
      cancelled = true;
    };
  }, [path, version]);

  if (error) return <div className="p-8 text-sm text-destructive font-mono">{error}</div>;
  if (content === null) return <PageSkeleton />;
  return <KiwiPage path={path} scope={SPLIT_PAGE_SCOPE} content={content} tree={tree} onNavigate={onNavigate} />;
}
