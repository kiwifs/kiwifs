import { afterEach, describe, expect, it, vi } from "vitest";
import {
  EMPTY_SPLIT_VIEW,
  SPLIT_DEFAULT_SIZE,
  SPLIT_MAX_SIZE,
  SPLIT_MIN_SIZE,
  SPLIT_VIEW_STORAGE_KEY,
  canOpenInSplit,
  clampSplitSize,
  loadSplitView,
  parseSplitView,
  saveSplitView,
  visibleSplitPane,
} from "./splitView";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("canOpenInSplit", () => {
  it("accepts markdown pages", () => {
    expect(canOpenInSplit("notes/a.md")).toBe(true);
    expect(canOpenInSplit("README.MD")).toBe(true);
  });

  it("leaves canvases, whiteboards, folders and assets to the main pane", () => {
    expect(canOpenInSplit("board.canvas.json")).toBe(false);
    expect(canOpenInSplit("sketch.excalidraw.md")).toBe(false);
    expect(canOpenInSplit("notes")).toBe(false);
    expect(canOpenInSplit("img/a.png")).toBe(false);
    expect(canOpenInSplit("")).toBe(false);
    expect(canOpenInSplit(null)).toBe(false);
  });
});

describe("clampSplitSize", () => {
  it("keeps the pane within its bounds", () => {
    expect(clampSplitSize(35)).toBe(35);
    expect(clampSplitSize(5)).toBe(SPLIT_MIN_SIZE);
    expect(clampSplitSize(99)).toBe(SPLIT_MAX_SIZE);
  });

  it("falls back to an even split for anything that is not a size", () => {
    expect(clampSplitSize("40")).toBe(SPLIT_DEFAULT_SIZE);
    expect(clampSplitSize(Number.NaN)).toBe(SPLIT_DEFAULT_SIZE);
    expect(clampSplitSize(undefined)).toBe(SPLIT_DEFAULT_SIZE);
  });
});

describe("parseSplitView", () => {
  it("reads a stored pane and size", () => {
    expect(parseSplitView(JSON.stringify({ pane: { space: "team", path: "a.md" }, size: 40 }))).toEqual({
      pane: { space: "team", path: "a.md" },
      size: 40,
    });
  });

  it("keeps the revision of a compared version", () => {
    const state = parseSplitView(JSON.stringify({ pane: { space: null, path: "a.md", version: "abc123" }, size: 50 }));
    expect(state.pane).toEqual({ space: null, path: "a.md", version: "abc123" });
  });

  it("starts empty when nothing usable is stored", () => {
    expect(parseSplitView(null)).toEqual(EMPTY_SPLIT_VIEW);
    expect(parseSplitView("{not json")).toEqual(EMPTY_SPLIT_VIEW);
    expect(parseSplitView("[]")).toEqual({ pane: null, size: SPLIT_DEFAULT_SIZE });
    expect(parseSplitView('"a.md"')).toEqual(EMPTY_SPLIT_VIEW);
  });

  it("drops a malformed pane but keeps the size", () => {
    const size = 30;
    expect(parseSplitView(JSON.stringify({ pane: { space: null, path: "board.canvas.json" }, size })).pane).toBeNull();
    expect(parseSplitView(JSON.stringify({ pane: { space: null, path: 7 }, size })).pane).toBeNull();
    expect(parseSplitView(JSON.stringify({ pane: { space: "", path: "a.md" }, size })).pane).toBeNull();
    expect(parseSplitView(JSON.stringify({ pane: { path: "a.md" }, size })).pane).toBeNull();
    expect(parseSplitView(JSON.stringify({ pane: { space: null, path: "a.md" }, size: 500 })).size).toBe(SPLIT_MAX_SIZE);
  });

  it("ignores an empty revision", () => {
    expect(parseSplitView(JSON.stringify({ pane: { space: null, path: "a.md", version: "" } })).pane).toEqual({
      space: null,
      path: "a.md",
    });
  });
});

describe("visibleSplitPane", () => {
  const state = { pane: { space: "team", path: "a.md" }, size: 50 };

  it("shows the pane in the space it was opened in", () => {
    expect(visibleSplitPane(state, "team")).toBe(state.pane);
  });

  it("hides it in any other space", () => {
    expect(visibleSplitPane(state, null)).toBeNull();
    expect(visibleSplitPane(state, "other")).toBeNull();
    expect(visibleSplitPane({ pane: { space: null, path: "a.md" }, size: 50 }, "team")).toBeNull();
  });
});

describe("split view storage", () => {
  function stubSessionStorage() {
    const data = new Map<string, string>();
    vi.stubGlobal("sessionStorage", {
      getItem: (key: string) => data.get(key) ?? null,
      setItem: (key: string, value: string) => void data.set(key, value),
    });
    return data;
  }

  it("round-trips through sessionStorage", () => {
    const data = stubSessionStorage();
    const state = { pane: { space: null, path: "notes/a.md", version: "abc" }, size: 62 };
    saveSplitView(state);
    expect(data.has(SPLIT_VIEW_STORAGE_KEY)).toBe(true);
    expect(loadSplitView()).toEqual(state);
  });

  it("works without storage", () => {
    vi.stubGlobal("sessionStorage", {
      getItem: () => {
        throw new Error("denied");
      },
      setItem: () => {
        throw new Error("denied");
      },
    });
    expect(() => saveSplitView(EMPTY_SPLIT_VIEW)).not.toThrow();
    expect(loadSplitView()).toEqual(EMPTY_SPLIT_VIEW);
  });
});
