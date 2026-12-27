// @vitest-environment happy-dom

import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { OpenInSplitContext } from "@kw/lib/splitView";
import { PreviewCard, WikiLinkPreview } from "./WikiLinkPreview";

describe("wiki-link preview card", () => {
  it("shows title, path, snippet and tags", () => {
    const html = renderToStaticMarkup(
      <PreviewCard
        path="notes/alpha.md"
        state={{
          status: "ready",
          preview: { path: "notes/alpha.md", title: "Alpha", snippet: "First words of the page", tags: ["ops"] },
        }}
      />,
    );
    expect(html).toContain("Alpha");
    expect(html).toContain("notes/alpha.md");
    expect(html).toContain("First words of the page");
    expect(html).toContain("#ops");
  });

  it("shows a skeleton while loading", () => {
    const html = renderToStaticMarkup(<PreviewCard path="notes/alpha.md" state={{ status: "loading" }} />);
    expect(html).toContain('aria-busy="true"');
    expect(html).toContain("animate-pulse");
  });

  it("says when the target is missing", () => {
    const html = renderToStaticMarkup(<PreviewCard path="nope.md" state={{ status: "missing" }} />);
    expect(html).toContain("Page not found");
    expect(html).toContain("nope.md");
  });

  it("renders only the link until hovered", () => {
    const html = renderToStaticMarkup(
      <WikiLinkPreview path="notes/alpha.md">
        <a href="/page/notes/alpha.md" className="wiki-link">Alpha</a>
      </WikiLinkPreview>,
    );
    expect(html).toBe('<a href="/page/notes/alpha.md" class="wiki-link" data-state="closed">Alpha</a>');
  });
});

describe("wiki-link split view context menu", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    (globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(() => {
    act(() => root.unmount());
    host.remove();
    vi.restoreAllMocks();
  });

  function menuItems() {
    return Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]'));
  }

  it("offers 'Open in split view' on right-click and invokes the split handler", async () => {
    const openInSplit = vi.fn();
    await act(async () => {
      root.render(
        <OpenInSplitContext.Provider value={openInSplit}>
          <WikiLinkPreview path="notes/alpha.md">
            <a href="/page/notes/alpha.md" className="wiki-link">Alpha</a>
          </WikiLinkPreview>
        </OpenInSplitContext.Provider>,
      );
    });

    const link = host.querySelector("a.wiki-link") as HTMLAnchorElement;
    await act(async () => {
      link.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, button: 2 }));
    });

    const labels = menuItems().map((el) => el.textContent?.trim());
    expect(labels).toEqual(["Open in split view", "Open in new tab", "Copy link address"]);

    const splitItem = menuItems().find((el) => el.textContent?.trim() === "Open in split view")!;
    await act(async () => {
      splitItem.click();
    });
    expect(openInSplit).toHaveBeenCalledTimes(1);
    expect(openInSplit).toHaveBeenCalledWith("notes/alpha.md");
  });

  it.each([
    { label: "missing page", path: "notes/missing.md", missing: true, openInSplit: vi.fn() },
    { label: "canvas file", path: "boards/map.canvas", missing: false, openInSplit: vi.fn() },
    { label: "whiteboard file", path: "boards/sketch.excalidraw.md", missing: false, openInSplit: vi.fn() },
    { label: "split disabled", path: "notes/alpha.md", missing: false, openInSplit: null },
  ])("keeps the native menu for $label", async ({ path, missing, openInSplit }) => {
    await act(async () => {
      root.render(
        <OpenInSplitContext.Provider value={openInSplit}>
          <WikiLinkPreview path={path} missing={missing}>
            <a href={`/page/${path}`} className="wiki-link">Target</a>
          </WikiLinkPreview>
        </OpenInSplitContext.Provider>,
      );
    });

    const link = host.querySelector("a.wiki-link") as HTMLAnchorElement;
    await act(async () => {
      link.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, button: 2 }));
    });
    expect(menuItems()).toHaveLength(0);
  });
});
