import { useEffect, useState, type ReactElement } from "react";
import { Columns2, Copy, ExternalLink } from "lucide-react";
import { HoverCard, HoverCardContent, HoverCardTrigger } from "@kw/components/ui/hover-card";
import { Card, CardContent, CardHeader, CardTitle } from "@kw/components/ui/card";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "@kw/components/ui/context-menu";
import { loadPagePreview, type PagePreview } from "@kw/lib/pagePreview";
import { canOpenInSplit, useOpenInSplit } from "@kw/lib/splitView";

export type PreviewState =
  | { status: "loading" }
  | { status: "ready"; preview: PagePreview }
  | { status: "missing" }
  | { status: "error" };

type Props = {
  /** Resolved page path, e.g. `notes/foo.md`. */
  path: string;
  space?: string;
  /** The link points at a page that does not exist yet; skip the fetch. */
  missing?: boolean;
  children: ReactElement;
};

export function WikiLinkPreview({ path, space, missing = false, children }: Props) {
  const openInSplit = useOpenInSplit();
  const [open, setOpen] = useState(false);
  const [state, setState] = useState<PreviewState>(missing ? { status: "missing" } : { status: "loading" });

  useEffect(() => {
    if (missing) {
      setState({ status: "missing" });
      return;
    }
    if (!open) {
      if (space) setState({ status: "loading" });
      return;
    }
    setState((s) => (s.status === "error" ? { status: "loading" } : s));
    let cancelled = false;
    loadPagePreview(path, space).then(
      (preview) => {
        if (!cancelled) setState(preview ? { status: "ready", preview } : { status: "missing" });
      },
      () => {
        if (!cancelled) setState({ status: "error" });
      },
    );
    return () => {
      cancelled = true;
    };
  }, [open, path, missing, space]);

  const trigger = (
    <HoverCardTrigger
      asChild
      // Radix also opens on focus; keep tab navigation free of popovers.
      onFocus={(e) => e.preventDefault()}
    >
      {children}
    </HoverCardTrigger>
  );

  return (
    <HoverCard openDelay={300} closeDelay={100} open={open} onOpenChange={setOpen}>
      {openInSplit && !space && !missing && canOpenInSplit(path) ? (
        <ContextMenu onOpenChange={(menuOpen) => menuOpen && setOpen(false)}>
          <ContextMenuTrigger asChild>{trigger}</ContextMenuTrigger>
          <WikiLinkMenu href={(children.props as { href?: string }).href} onOpenInSplit={() => openInSplit(path)} />
        </ContextMenu>
      ) : (
        trigger
      )}
      <HoverCardContent
        align="start"
        className="w-80 max-w-[320px] border-0 bg-transparent p-0 shadow-none"
        onClick={(e) => e.stopPropagation()}
      >
        <PreviewCard path={space ? space + "/" + path : path} state={state} />
      </HoverCardContent>
    </HoverCard>
  );
}

/**
 * Right-clicking a wiki link opens this instead of the browser's menu, so it
 * keeps the browser's two link actions people reach for.
 */
function WikiLinkMenu({ href, onOpenInSplit }: { href?: string; onOpenInSplit: () => void }) {
  const url = href ? new URL(href, window.location.href).href : null;
  return (
    <ContextMenuContent>
      <ContextMenuItem onSelect={onOpenInSplit}>
        <Columns2 className="h-3.5 w-3.5" />
        Open in split view
      </ContextMenuItem>
      {url && (
        <>
          <ContextMenuSeparator />
          <ContextMenuItem onSelect={() => window.open(url, "_blank", "noopener")}>
            <ExternalLink className="h-3.5 w-3.5" />
            Open in new tab
          </ContextMenuItem>
          <ContextMenuItem
            onSelect={() => {
              navigator.clipboard.writeText(url).catch((e) => console.error("Failed to copy link:", e));
            }}
          >
            <Copy className="h-3.5 w-3.5" />
            Copy link address
          </ContextMenuItem>
        </>
      )}
    </ContextMenuContent>
  );
}

export function PreviewCard({ path, state }: { path: string; state: PreviewState }) {
  if (state.status === "loading") {
    return (
      <Card className="shadow-md" aria-busy="true" aria-label="Loading preview">
        <CardHeader className="space-y-2 p-4">
          <div className="h-4 w-2/3 animate-pulse rounded bg-muted" />
          <div className="h-3 w-1/3 animate-pulse rounded bg-muted" />
        </CardHeader>
        <CardContent className="space-y-2 p-4 pt-0">
          <div className="h-3 w-full animate-pulse rounded bg-muted" />
          <div className="h-3 w-5/6 animate-pulse rounded bg-muted" />
        </CardContent>
      </Card>
    );
  }

  if (state.status !== "ready") {
    return (
      <Card className="shadow-md">
        <CardHeader className="space-y-1 p-4">
          <CardTitle className="text-sm">
            {state.status === "missing" ? "Page not found" : "Preview unavailable"}
          </CardTitle>
          <div className="truncate font-mono text-xs text-muted-foreground">{path}</div>
        </CardHeader>
        {state.status === "missing" && (
          <CardContent className="p-4 pt-0 text-xs text-muted-foreground">Click the link to create it.</CardContent>
        )}
      </Card>
    );
  }

  const { preview } = state;
  return (
    <Card className="shadow-md">
      <CardHeader className="space-y-1 p-4">
        <CardTitle className="text-sm leading-snug">{preview.title}</CardTitle>
        <div className="truncate font-mono text-xs text-muted-foreground">{preview.path}</div>
      </CardHeader>
      {(preview.snippet || preview.tags.length > 0) && (
        <CardContent className="space-y-2 p-4 pt-0">
          {preview.snippet && <p className="text-xs leading-relaxed text-foreground/80">{preview.snippet}</p>}
          {preview.tags.length > 0 && (
            <div className="flex flex-wrap gap-1">
              {preview.tags.map((tag) => (
                <span key={tag} className="rounded bg-muted px-1.5 py-0.5 text-[11px] text-muted-foreground">
                  #{tag}
                </span>
              ))}
            </div>
          )}
        </CardContent>
      )}
    </Card>
  );
}
