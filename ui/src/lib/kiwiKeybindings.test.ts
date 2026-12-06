import { describe, expect, it } from "vitest";
import {
  DEFAULT_KEYBINDINGS,
  buildChordIndex,
  eventMatchesChord,
  formatChordDisplay,
  isBareHelpKey,
  matchBoundAction,
  mergeKeybindings,
  normalizeChord,
} from "./kiwiKeybindings";

describe("normalizeChord", () => {
  it("canonicalizes modifier order and aliases", () => {
    expect(normalizeChord("Ctrl+Shift+B")).toBe("mod+shift+b");
    expect(normalizeChord("Mod+K")).toBe("mod+k");
    expect(normalizeChord("Escape")).toBe("escape");
  });

  it("spells backslash either way", () => {
    expect(normalizeChord("Mod+Backslash")).toBe("mod+\\");
    expect(normalizeChord("Ctrl+\\")).toBe("mod+\\");
  });
});

describe("eventMatchesChord", () => {
  it("matches mod shortcuts cross-browser", () => {
    const e = {
      key: "k",
      ctrlKey: true,
      metaKey: false,
      shiftKey: false,
      altKey: false,
    } as KeyboardEvent;
    expect(eventMatchesChord(e, "Mod+K")).toBe(true);
  });

  it("matches help shortcut on slash and question mark", () => {
    const slash = {
      key: "/",
      ctrlKey: true,
      metaKey: false,
      shiftKey: false,
      altKey: false,
    } as KeyboardEvent;
    const question = {
      key: "?",
      ctrlKey: true,
      metaKey: false,
      shiftKey: true,
      altKey: false,
    } as KeyboardEvent;
    expect(eventMatchesChord(slash, "Mod+/")).toBe(true);
    expect(eventMatchesChord(question, "Mod+/")).toBe(true);
  });
});

describe("mergeKeybindings", () => {
  it("keeps defaults when config is empty", () => {
    const merged = mergeKeybindings(null);
    expect(merged.search).toBe(DEFAULT_KEYBINDINGS.search);
  });

  it("applies server overrides", () => {
    const merged = mergeKeybindings({
      bindings: { search: "mod+j" },
      defaults: DEFAULT_KEYBINDINGS,
      conflicts: [],
    });
    expect(merged.search).toBe("mod+j");
    expect(merged.save).toBe(DEFAULT_KEYBINDINGS.save);
  });
});

describe("matchBoundAction", () => {
  it("returns the first matching action", () => {
    const bindings = mergeKeybindings({
      bindings: { graph: "mod+g" },
      defaults: DEFAULT_KEYBINDINGS,
      conflicts: [],
    });
    const e = {
      key: "g",
      ctrlKey: true,
      metaKey: false,
      shiftKey: false,
      altKey: false,
    } as KeyboardEvent;
    expect(matchBoundAction(e, bindings)).toBe("graph");
  });

  it("toggles split view on Mod+\\ by default", () => {
    const e = {
      key: "\\",
      ctrlKey: false,
      metaKey: true,
      shiftKey: false,
      altKey: false,
    } as KeyboardEvent;
    expect(matchBoundAction(e, mergeKeybindings(null))).toBe("toggle_split_view");
  });
});

describe("buildChordIndex", () => {
  it("groups actions by normalized chord", () => {
    const bindings = mergeKeybindings({
      bindings: { search: "mod+k", new_page: "mod+k" },
      defaults: DEFAULT_KEYBINDINGS,
      conflicts: [],
    });
    const index = buildChordIndex(bindings);
    expect(index.get("mod+k")?.sort()).toEqual(["new_page", "search"]);
  });
});

describe("formatChordDisplay", () => {
  it("formats mod shortcuts for display", () => {
    expect(formatChordDisplay("mod+k")).toMatch(/K/i);
  });
});

describe("isBareHelpKey", () => {
  const ev = (target: unknown, extra: Partial<KeyboardEvent> = {}) =>
    ({ key: "?", shiftKey: true, ctrlKey: false, metaKey: false, altKey: false, target, ...extra }) as unknown as KeyboardEvent;

  it("matches ? outside editable elements", () => {
    expect(isBareHelpKey(ev({ tagName: "BODY", isContentEditable: false }))).toBe(true);
    expect(isBareHelpKey(ev(null))).toBe(true);
  });

  it("ignores ? while typing", () => {
    expect(isBareHelpKey(ev({ tagName: "INPUT", isContentEditable: false }))).toBe(false);
    expect(isBareHelpKey(ev({ tagName: "TEXTAREA", isContentEditable: false }))).toBe(false);
    expect(isBareHelpKey(ev({ tagName: "DIV", isContentEditable: true }))).toBe(false);
  });

  it("leaves ? to Excalidraw inside a whiteboard", () => {
    const canvas = { tagName: "CANVAS", isContentEditable: false, closest: (sel: string) => (sel === ".excalidraw" ? {} : null) };
    expect(isBareHelpKey(ev(canvas))).toBe(false);
  });

  it("ignores modified keys", () => {
    expect(isBareHelpKey(ev(null, { ctrlKey: true }))).toBe(false);
    expect(isBareHelpKey(ev(null, { key: "/" }))).toBe(false);
  });
});
