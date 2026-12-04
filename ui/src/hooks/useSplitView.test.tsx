// @vitest-environment happy-dom

import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { SPLIT_DEFAULT_SIZE, SPLIT_VIEW_STORAGE_KEY } from "@kw/lib/splitView";
import { useSplitView, type SplitView } from "./useSplitView";

let container: HTMLDivElement;
let root: Root;
let split: SplitView;

function Host({ space }: { space: string | null }) {
  split = useSplitView(space);
  return null;
}

async function render(space: string | null = null) {
  await act(async () => root.render(<Host space={space} />));
}

beforeEach(() => {
  (globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;
  sessionStorage.clear();
  container = document.createElement("div");
  document.body.append(container);
  root = createRoot(container);
});

afterEach(async () => {
  await act(async () => root.unmount());
  container.remove();
});

describe("useSplitView", () => {
  it("opens, navigates, resizes and closes the secondary pane", async () => {
    await render();
    expect(split.pane).toBeNull();
    expect(split.size).toBe(SPLIT_DEFAULT_SIZE);

    await act(async () => split.open("a.md"));
    expect(split.pane).toEqual({ space: null, path: "a.md" });

    await act(async () => split.navigate("b.md"));
    expect(split.pane).toEqual({ space: null, path: "b.md" });

    await act(async () => split.resize(64));
    expect(split.size).toBe(64);

    await act(async () => split.close());
    expect(split.pane).toBeNull();
    expect(split.size).toBe(64);
  });

  it("shows a compared revision until the pane moves to another page", async () => {
    await render();
    await act(async () => split.open("a.md", "abc123"));
    expect(split.pane).toEqual({ space: null, path: "a.md", version: "abc123" });

    await act(async () => split.navigate("a.md"));
    expect(split.pane).toEqual({ space: null, path: "a.md" });
  });

  it("survives a reload of the tab", async () => {
    await render();
    await act(async () => {
      split.open("notes/a.md");
      split.resize(30);
    });
    expect(JSON.parse(sessionStorage.getItem(SPLIT_VIEW_STORAGE_KEY)!)).toEqual({
      pane: { space: null, path: "notes/a.md" },
      size: 30,
    });

    await act(async () => root.unmount());
    root = createRoot(container);
    await render();
    expect(split.pane).toEqual({ space: null, path: "notes/a.md" });
    expect(split.size).toBe(30);
  });

  it("shows the pane only in the space it was opened in", async () => {
    await render("team");
    await act(async () => split.open("a.md"));

    await render(null);
    expect(split.pane).toBeNull();

    await render("team");
    expect(split.pane).toEqual({ space: "team", path: "a.md" });
  });
});
