// @vitest-environment happy-dom

import { act, useEffect, useRef, useState } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { SaveHandle } from "./components/KiwiEditor";
import { DEFAULT_PAGE_SCOPE, usePageScope } from "./lib/pageScope";
import { useOpenInSplit } from "./lib/splitView";
import { api, getCurrentSpace, getSpaceEpoch, setCurrentSpace, setPrimarySpace } from "./lib/api";
import { useUIConfigStore } from "./lib/uiConfigStore";

const editorHarness = vi.hoisted(() => ({
  saveImpl: vi.fn<() => Promise<boolean>>(async () => true),
  discardImpl: vi.fn<() => void>(),
  unmountFlush: vi.fn<(path: string, text: string, space: string | null) => void>(),
}));

vi.mock("./components/KiwiPage", () => ({
  KiwiPage: ({
    path = "",
    scope = DEFAULT_PAGE_SCOPE,
    onEdit,
    onDeleted,
    onMoved,
  }: {
    path?: string;
    scope?: string;
    onEdit?: () => void;
    onDeleted?: () => void;
    onMoved?: (p: string) => void;
  }) => {
    const openInSplit = useOpenInSplit();
    const pane = scope || "main";
    return (
      <div data-testid={`page-${pane}`} data-path={path} data-scope={pane}>
        <span>{path}</span>
        {onEdit && (
          <button type="button" data-action="edit" onClick={onEdit}>
            Edit
          </button>
        )}
        {onDeleted && (
          <button type="button" data-action="delete" onClick={onDeleted}>
            Delete
          </button>
        )}
        {onMoved && (
          <button type="button" data-action="move" onClick={() => onMoved("notes/renamed.md")}>
            Move
          </button>
        )}
        {openInSplit && (
          <button type="button" data-action="open-other-split" onClick={() => openInSplit("notes/other.md")}>
            Open other in split
          </button>
        )}
      </div>
    );
  },
}));

vi.mock("./components/KiwiEditor", () => ({
  KiwiEditor: ({
    path,
    saveRef,
    onClose,
    flushOnUnmount,
    onAutoSaved,
  }: {
    path: string;
    saveRef?: React.MutableRefObject<SaveHandle | null>;
    onClose: () => void;
    flushOnUnmount?: boolean;
    onAutoSaved?: (p: string) => void;
  }) => {
    const [text, setText] = useState("initial");
    const dirtyRef = useRef(false);
    const textRef = useRef(text);
    textRef.current = text;
    const scope = usePageScope();

    useEffect(() => {
      if (!saveRef) return;
      saveRef.current = {
        save: async () => {
          await editorHarness.saveImpl();
          dirtyRef.current = false;
        },
        saveIfDirty: async () => {
          if (!dirtyRef.current) return true;
          const ok = await editorHarness.saveImpl();
          if (ok) dirtyRef.current = false;
          return ok;
        },
        discard: () => {
          editorHarness.discardImpl();
          dirtyRef.current = false;
        },
      };
      return () => {
        saveRef.current = null;
      };
    }, [saveRef]);

    useEffect(() => {
      const mountedSpace = getCurrentSpace();
      const mountedEpoch = getSpaceEpoch();
      return () => {
        if (
          flushOnUnmount &&
          dirtyRef.current &&
          getCurrentSpace() === mountedSpace &&
          getSpaceEpoch() === mountedEpoch
        ) {
          editorHarness.unmountFlush(path, textRef.current, getCurrentSpace());
          onAutoSaved?.(path);
        }
      };
    }, [flushOnUnmount, path, onAutoSaved]);

    return (
      <div data-testid="mock-editor" data-path={path} data-scope={scope || "main"}>
        <button type="button" data-action="close-editor" onClick={onClose}>Close</button>
        <input
          aria-label={`Editor for ${path}`}
          value={text}
          onChange={(e) => {
            dirtyRef.current = true;
            setText(e.target.value);
          }}
        />
      </div>
    );
  },
}));

vi.mock("./components/KiwiGraph", () => ({
  KiwiGraph: ({ onClose }: { onClose: () => void }) => (
    <div data-testid="mock-graph">
      <button type="button" onClick={onClose}>Close graph</button>
    </div>
  ),
}));

import App from "./App";

class StubEventSource {
  onerror: (() => void) | null = null;
  addEventListener() {}
  removeEventListener() {}
  close() {}
}

let container: HTMLDivElement;
let root: Root;

function mockAppApis(spaces: Array<{ name: string }> = [{ name: "default" }]) {
  vi.spyOn(api, "listSpaces").mockResolvedValue({ spaces } as never);
  vi.spyOn(api, "tree").mockResolvedValue({
    name: "root",
    path: "",
    isDir: true,
    children: [
      { name: "alpha.md", path: "notes/alpha.md", isDir: false },
      { name: "other.md", path: "notes/other.md", isDir: false },
    ],
  } as never);
  vi.spyOn(api, "getUIConfig").mockResolvedValue({
    branding: { name: "KiwiFS", welcomeTitle: "Welcome", welcomeMessage: "Hello", hasCustomLogo: false },
    features: { edit: true, graph: true },
    themeLocked: true,
    sidebar: {},
  } as never);
  vi.spyOn(api, "getPreferences").mockResolvedValue({} as never);
  vi.spyOn(api, "putPreferences").mockResolvedValue({} as never);
  vi.spyOn(api, "getKeybindings").mockResolvedValue({} as never);
  vi.spyOn(api, "getTheme").mockResolvedValue({});
  vi.spyOn(api, "getCustomCSS").mockResolvedValue("");
  vi.spyOn(api, "publishedPages").mockResolvedValue({ pages: [] } as never);
  vi.spyOn(api, "getThemePresets").mockResolvedValue({ presets: [], allowedPresets: ["default"], errors: [] });
}

async function flush() {
  for (let i = 0; i < 6; i++) {
    await act(async () => {
      await Promise.resolve();
    });
  }
}

function pressChord(key: string) {
  window.dispatchEvent(new KeyboardEvent("keydown", { key, ctrlKey: true, bubbles: true, cancelable: true }));
}

function setInputValue(input: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!;
  setter.call(input, value);
  input.dispatchEvent(new Event("input", { bubbles: true }));
}

async function renderAt(url: string, spaces?: Array<{ name: string }>) {
  history.replaceState(null, "", "/");
  mockAppApis(spaces);
  await useUIConfigStore.getState().load();
  await act(async () => {
    root.render(<App />);
  });
  await flush();
  if (url !== "/") {
    await act(async () => {
      history.replaceState(null, "", url);
      window.dispatchEvent(new PopStateEvent("popstate"));
    });
    await flush();
  }
}

beforeEach(() => {
  (globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;
  (globalThis as Record<string, unknown>).EventSource = StubEventSource;
  if (!window.matchMedia) {
    Object.defineProperty(window, "matchMedia", {
      writable: true,
      value: () => ({ matches: false, addEventListener: () => {}, removeEventListener: () => {} }),
    });
  }
  localStorage.clear();
  sessionStorage.clear();
  setPrimarySpace(null);
  setCurrentSpace(null);
  editorHarness.saveImpl.mockReset();
  editorHarness.saveImpl.mockResolvedValue(true);
  editorHarness.discardImpl.mockReset();
  editorHarness.unmountFlush.mockReset();
  useUIConfigStore.setState({ themeLocked: false, loaded: false });
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
});

afterEach(() => {
  act(() => root.unmount());
  container.remove();
  sessionStorage.clear();
  useUIConfigStore.setState({ themeLocked: false, loaded: false });
  vi.restoreAllMocks();
});

describe("App split view integration", () => {
  it("covers all toggle_split_view (Mod+\\) branches", async () => {
    // 1. No active page on start screen: Mod+\ is a no-op.
    await renderAt("/");
    await act(async () => pressChord("\\"));
    await flush();
    expect(container.querySelector('[aria-label="Split view"]')).toBeNull();

    // Navigate to a markdown page.
    await act(async () => {
      history.replaceState(null, "", "/page/notes/alpha.md");
      window.dispatchEvent(new PopStateEvent("popstate"));
    });
    await flush();
    expect(container.querySelector('[data-testid="page-main"]')?.getAttribute("data-path")).toBe("notes/alpha.md");

    // 2. Closed + eligible active page: Mod+\ opens split view on the active page.
    await act(async () => pressChord("\\"));
    await flush();
    expect(container.querySelector('[aria-label="Split view"]')).not.toBeNull();
    expect(container.querySelector('[data-testid="page-split"]')?.getAttribute("data-path")).toBe("notes/alpha.md");

    // 3. Open + hidden behind a full-screen view (Graph): Mod+\ closes Graph and reveals split view.
    await act(async () => pressChord("g"));
    await flush();
    expect(container.querySelector('[data-testid="mock-graph"]')).not.toBeNull();
    expect(container.querySelector('[aria-label="Split view"]')).toBeNull();

    await act(async () => pressChord("\\"));
    await flush();
    expect(container.querySelector('[data-testid="mock-graph"]')).toBeNull();
    expect(container.querySelector('[aria-label="Split view"]')).not.toBeNull();

    // 4. Open + visible: Mod+\ closes split view.
    await act(async () => pressChord("\\"));
    await flush();
    expect(container.querySelector('[aria-label="Split view"]')).toBeNull();
  });

  it("saves dirty edits in the split editor on close button, Mod+\\, Open in split view, and full-screen view", async () => {
    await renderAt("/page/notes/alpha.md");

    const openAndEditSplit = async (value: string) => {
      if (!container.querySelector('[aria-label="Split view"]')) {
        await act(async () => pressChord("\\"));
        await flush();
      }
      const editBtn = container.querySelector('[data-testid="page-split"] [data-action="edit"]') as HTMLButtonElement;
      await act(async () => editBtn.click());
      await flush();
      const input = container.querySelector('input[aria-label^="Editor for "]') as HTMLInputElement;
      await act(async () => setInputValue(input, value));
      await flush();
    };

    // 1. Close button (✕) saves before closing; keeps editor open if save fails.
    await openAndEditSplit("draft-1");
    editorHarness.saveImpl.mockResolvedValueOnce(false);
    const closeBtn = container.querySelector('button[aria-label="Close split view"]') as HTMLButtonElement;
    await act(async () => closeBtn.click());
    await flush();
    expect(editorHarness.saveImpl).toHaveBeenCalledTimes(1);
    expect(container.querySelector('[data-testid="mock-editor"]')).not.toBeNull();

    await act(async () => closeBtn.click());
    await flush();
    expect(editorHarness.saveImpl).toHaveBeenCalledTimes(2);
    expect(container.querySelector('[aria-label="Split view"]')).toBeNull();

    // 2. Mod+\ saves before closing.
    await openAndEditSplit("draft-2");
    await act(async () => pressChord("\\"));
    await flush();
    expect(editorHarness.saveImpl).toHaveBeenCalledTimes(3);
    expect(container.querySelector('[aria-label="Split view"]')).toBeNull();

    // 3. "Open in split view" for another page saves before switching.
    await openAndEditSplit("draft-3");
    const openOther = container.querySelector('[data-testid="page-main"] [data-action="open-other-split"]') as HTMLButtonElement;
    await act(async () => openOther.click());
    await flush();
    expect(editorHarness.saveImpl).toHaveBeenCalledTimes(4);
    expect(container.querySelector('[data-testid="page-split"]')?.getAttribute("data-path")).toBe("notes/other.md");

    // 4. Opening a full-screen view (Graph) flushes dirty edits on unmount.
    await openAndEditSplit("draft-4");
    await act(async () => pressChord("g"));
    await flush();
    expect(container.querySelector('[data-testid="mock-graph"]')).not.toBeNull();
    expect(editorHarness.unmountFlush).toHaveBeenCalledWith("notes/other.md", "draft-4", null);
  });

  it("keeps the split editor open if its own Close button cannot save", async () => {
    await renderAt("/page/notes/alpha.md");
    await act(async () => pressChord("\\"));
    await flush();
    const edit = container.querySelector<HTMLButtonElement>('[data-testid="page-split"] [data-action="edit"]')!;
    await act(async () => edit.click());
    const input = container.querySelector<HTMLInputElement>('input[aria-label^="Editor for "]')!;
    await act(async () => setInputValue(input, "draft"));
    const close = container.querySelector<HTMLButtonElement>('[data-action="close-editor"]')!;
    editorHarness.saveImpl.mockResolvedValueOnce(false);
    await act(async () => close.click());
    expect(container.contains(input)).toBe(true);
    expect(input.value).toBe("draft");
    expect(editorHarness.unmountFlush).not.toHaveBeenCalled();

    await act(async () => close.click());
    expect(container.querySelector('[data-testid="mock-editor"]')).toBeNull();
    expect(container.querySelector('[data-testid="page-split"]')).not.toBeNull();
    expect(editorHarness.saveImpl).toHaveBeenCalledTimes(2);
  });

  it("updates or closes the secondary pane when the main page is moved or deleted", async () => {
    await renderAt("/page/notes/alpha.md");
    await act(async () => pressChord("\\"));
    await flush();
    expect(container.querySelector('[data-testid="page-split"]')?.getAttribute("data-path")).toBe("notes/alpha.md");

    // Moving the main page updates the secondary pane to the new path.
    const moveBtn = container.querySelector('[data-testid="page-main"] [data-action="move"]') as HTMLButtonElement;
    await act(async () => moveBtn.click());
    await flush();
    expect(container.querySelector('[data-testid="page-main"]')?.getAttribute("data-path")).toBe("notes/renamed.md");
    expect(container.querySelector('[data-testid="page-split"]')?.getAttribute("data-path")).toBe("notes/renamed.md");

    // Deleting the main page closes the secondary pane instead of leaving it on a 404.
    const deleteBtn = container.querySelector('[data-testid="page-main"] [data-action="delete"]') as HTMLButtonElement;
    await act(async () => deleteBtn.click());
    await flush();
    expect(container.querySelector('[aria-label="Split view"]')).toBeNull();
  });

  it("discards unsaved split edits when deleting or moving the same page in the main pane", async () => {
    const writeSpy = vi.spyOn(api, "writeFile").mockResolvedValue({ path: "", etag: "" });
    await renderAt("/page/notes/alpha.md");

    const openAndEditSplit = async (value: string) => {
      if (!container.querySelector('[aria-label="Split view"]')) {
        await act(async () => pressChord("\\"));
        await flush();
      }
      const editBtn = container.querySelector('[data-testid="page-split"] [data-action="edit"]') as HTMLButtonElement;
      await act(async () => editBtn.click());
      await flush();
      const input = container.querySelector('input[aria-label^="Editor for "]') as HTMLInputElement;
      await act(async () => setInputValue(input, value));
      await flush();
    };

    // Moving in the main pane discards pending split edits so the old path is not recreated.
    await openAndEditSplit("unsaved before move");
    const moveBtn = container.querySelector('[data-testid="page-main"] [data-action="move"]') as HTMLButtonElement;
    await act(async () => moveBtn.click());
    await flush();
    expect(editorHarness.discardImpl).toHaveBeenCalledTimes(1);
    expect(editorHarness.unmountFlush).not.toHaveBeenCalled();
    expect(writeSpy).not.toHaveBeenCalled();
    expect(container.querySelector('[data-testid="page-split"]')?.getAttribute("data-path")).toBe("notes/renamed.md");

    // Deleting in the main pane discards pending split edits so the deleted page is not recreated.
    await openAndEditSplit("unsaved before delete");
    const deleteBtn = container.querySelector('[data-testid="page-main"] [data-action="delete"]') as HTMLButtonElement;
    await act(async () => deleteBtn.click());
    await flush();
    expect(editorHarness.discardImpl).toHaveBeenCalledTimes(2);
    expect(editorHarness.unmountFlush).not.toHaveBeenCalled();
    expect(writeSpy).not.toHaveBeenCalled();
    expect(container.querySelector('[aria-label="Split view"]')).toBeNull();
  });

  it("does not flush unsaved split edits into the new space when switching spaces", async () => {
    const writeSpy = vi.spyOn(api, "writeFile").mockResolvedValue({ path: "", etag: "" });
    await renderAt("/page/notes/alpha.md", [{ name: "default" }, { name: "other" }]);

    // Open split view and make an unsaved edit in the primary space.
    await act(async () => pressChord("\\"));
    await flush();
    const editBtn = container.querySelector('[data-testid="page-split"] [data-action="edit"]') as HTMLButtonElement;
    await act(async () => editBtn.click());
    await flush();
    const input = container.querySelector('input[aria-label^="Editor for "]') as HTMLInputElement;
    await act(async () => setInputValue(input, "unsaved in default space"));
    await flush();

    // Switch to another space via browser history navigation (popstate).
    await act(async () => {
      history.replaceState(null, "", "/s/other/page/notes/alpha.md");
      window.dispatchEvent(new PopStateEvent("popstate"));
    });
    await flush();

    expect(getCurrentSpace()).toBe("other");
    expect(container.querySelector('[aria-label="Split view"]')).toBeNull();
    expect(editorHarness.unmountFlush).not.toHaveBeenCalled();
    expect(writeSpy).not.toHaveBeenCalled();
  });
});
