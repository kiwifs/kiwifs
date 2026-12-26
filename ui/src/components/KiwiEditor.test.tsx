// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { KiwiEditor, type SaveHandle } from "./KiwiEditor";

const harness = vi.hoisted(() => ({
  editor: {
    document: [] as { text: string }[],
    tryParseMarkdownToBlocks: vi.fn(async (body: string) =>
      body.split("\n").filter(Boolean).map((text) => ({ text }))),
    replaceBlocks: vi.fn(),
    blocksToMarkdownLossy: vi.fn(async (blocks: { text: string }[]) =>
      blocks.map((block) => block.text).filter(Boolean).join("\n\n")),
  },
  onChange: () => {},
  sourceProps: null as null | Record<string, unknown>,
  blockNoteOptions: null as null | { uploadFile: (file: File) => Promise<unknown> },
  fileEvent: null as null | ((event: { op: string; path?: string; etag?: string }) => Promise<void> | void),
  readFile: vi.fn(),
  writeFile: vi.fn(),
  uploadAsset: vi.fn(),
  space: null as string | null,
  spaceEpoch: 0,
  isExcalidraw: false,
  excalidrawOnChange: null as null | ((nextMd: string) => void),
}));

vi.mock("date-fns", () => ({ formatDistanceToNow: () => "just now" }));
vi.mock("@blocknote/core", () => ({
  filterSuggestionItems: vi.fn(),
  createExtension: (factory: unknown) => factory,
}));
vi.mock("@kw/lib/blockNoteMarkdown", () => ({
  parseMarkdownToBlocks: (editor: typeof harness.editor, markdown: string) =>
    editor.tryParseMarkdownToBlocks(markdown),
}));
vi.mock("@blocknote/react", () => ({
  useCreateBlockNote: (options: typeof harness.blockNoteOptions) => {
    harness.blockNoteOptions = options;
    return harness.editor;
  },
  FormattingToolbarController: () => null,
  SuggestionMenuController: () => null,
}));
vi.mock("@blocknote/mantine", () => ({
  BlockNoteView: ({ onChange }: { onChange: () => void }) => {
    harness.onChange = onChange;
    return <div aria-label="Mock visual editor" />;
  },
}));
vi.mock("@kw/lib/api", () => ({
  api: {
    readFile: harness.readFile,
    writeFile: harness.writeFile,
    uploadAsset: harness.uploadAsset,
    versions: async () => ({ versions: [] }),
  },
  getCurrentSpace: () => harness.space,
  getSpaceEpoch: () => harness.spaceEpoch,
}));
vi.mock("@kw/fences", () => ({ allFences: () => [] }));
vi.mock("@kw/lib/useSSE", () => ({
  useSSE: (handler: typeof harness.fileEvent) => {
    harness.fileEvent = handler;
  },
  eventTouchesPath: (event: { path?: string }, path: string) => event.path === path,
}));
const noSlashCommands = vi.hoisted(() => ({ commands: [], hide: [], warnings: [] }));
vi.mock("../hooks/useEditorSlashCommands", () => ({ useEditorSlashCommands: () => noSlashCommands }));
vi.mock("@kw/lib/editorSlashCommands", () => ({
  blockNoteSlashItems: () => [],
  uniqueSlashItemTitles: <T,>(items: T[]) => items,
}));
vi.mock("./ExcalidrawMarkdownPreview", () => ({
  isExcalidrawMarkdown: () => harness.isExcalidraw,
  ExcalidrawMarkdownEditor: ({ onChange }: { onChange: (nextMd: string) => void }) => {
    harness.excalidrawOnChange = onChange;
    return <div aria-label="Mock excalidraw editor" />;
  },
}));
vi.mock("./editor/FencePreview", () => ({ FencePreview: () => null }));
vi.mock("./editor/markdownSlashCommands", () => ({ splitFenceExample: vi.fn(), widgetCommandName: (lang: string) => lang }));
vi.mock("./editor/MarkdownSourceEditor", () => ({
  MarkdownSourceEditor: (props: { value: string; onChange: (text: string) => void; livePreview?: boolean }) => {
    harness.sourceProps = props;
    return (
      <textarea
        aria-label="Markdown source editor"
        data-live={props.livePreview ? "true" : undefined}
        value={props.value}
        onChange={(event) => props.onChange(event.target.value)}
      />
    );
  },
}));

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (error: Error) => void;
  const promise = new Promise<T>((done, fail) => { resolve = done; reject = fail; });
  return { promise, resolve, reject };
}

let container: HTMLDivElement;
let root: Root;
let unmounted: boolean;
let onSaved: ReturnType<typeof vi.fn<(path: string) => void>>;
let saveRef: { current: SaveHandle | null };

async function mount(
  content = "",
  path = "note.md",
  etag = '\"initial\"',
  onNavigate?: (path: string) => void,
  opts?: { flushOnUnmount?: boolean; onAutoSaved?: (path: string) => void },
) {
  harness.readFile.mockResolvedValue({ content, etag });
  await act(async () => {
    root.render(
      <KiwiEditor
        path={path}
        onClose={() => {}}
        onSaved={onSaved}
        onAutoSaved={opts?.onAutoSaved}
        saveRef={saveRef}
        onNavigate={onNavigate}
        flushOnUnmount={opts?.flushOnUnmount}
      />,
    );
  });
}

async function unmount() {
  if (unmounted) return;
  await act(async () => { root.unmount(); });
  unmounted = true;
}

async function editVisual(...paragraphs: string[]) {
  await act(async () => {
    harness.editor.document = paragraphs.map((text) => ({ text }));
    harness.onChange();
  });
}

async function advance(ms = 2000) {
  await act(async () => { await vi.advanceTimersByTimeAsync(ms); });
}

async function click(label: string) {
  const button = document.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`)
    ?? [...document.querySelectorAll<HTMLButtonElement>("button")].find((element) => element.textContent === label);
  expect(button, label).toBeTruthy();
  await act(async () => { button!.click(); });
}

async function input(label: string, value: string) {
  const element = document.querySelector<HTMLInputElement | HTMLTextAreaElement>(`[aria-label="${label}"]`)!;
  expect(element, label).toBeTruthy();
  await act(async () => {
    const prototype = element instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(prototype, "value")!.set!.call(element, value);
    element.dispatchEvent(new Event("input", { bubbles: true }));
  });
}

beforeEach(() => {
  (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
  vi.useFakeTimers();
  vi.resetAllMocks();
  localStorage.clear();
  harness.editor.document = [];
  harness.editor.replaceBlocks.mockImplementation((_previous, blocks) => { harness.editor.document = blocks; });
  harness.writeFile.mockResolvedValue({ etag: "saved" });
  harness.space = null;
  harness.spaceEpoch = 0;
  harness.isExcalidraw = false;
  harness.excalidrawOnChange = null;
  onSaved = vi.fn();
  saveRef = { current: null };
  container = document.createElement("div");
  document.body.append(container);
  root = createRoot(container);
  unmounted = false;
});

afterEach(async () => {
  await unmount();
  container.remove();
  vi.useRealTimers();
});

describe("editor save synchronization", () => {
  it("loads Markdown once, preserves live blocks after autosave, and keeps newer edits dirty through the saved flash", async () => {
    await mount();
    expect(harness.editor.tryParseMarkdownToBlocks).toHaveBeenCalledTimes(1);
    await editVisual("test", "", "/");
    const liveDocument = harness.editor.document;
    await advance();
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(harness.editor.document).toBe(liveDocument);
    expect(harness.editor.document.map((block) => block.text)).toEqual(["test", "", "/"]);
    expect(harness.editor.tryParseMarkdownToBlocks).toHaveBeenCalledTimes(1);
    expect(onSaved).not.toHaveBeenCalled();
    await advance(1000);
    await editVisual("second");
    await advance(1000);
    expect(container.querySelector('[role="status"]')!.textContent).toContain("Unsaved");
  });

  it("keeps edits and frontmatter made during a save, then saves them with the new ETag", async () => {
    const response = deferred<{ etag: string }>();
    harness.writeFile.mockReturnValueOnce(response.promise);
    await mount("---\ntitle: Original\n---\nold");
    await editVisual("first");
    await advance();
    await editVisual("second", "", "/");
    await input("Frontmatter YAML", "title: Newer\ntags: [draft]");
    const liveDocument = harness.editor.document;
    // The next debounce expires before the first request finishes.
    await advance();
    await act(async () => { response.resolve({ etag: "first" }); });
    expect(harness.editor.document).toBe(liveDocument);
    expect(document.querySelector<HTMLTextAreaElement>('[aria-label="Frontmatter YAML"]')!.value).toContain("title: Newer");
    expect(container.querySelector('[role="status"]')!.textContent).toContain("Unsaved");
    await advance();
    expect(harness.writeFile).toHaveBeenCalledTimes(2);
    expect(harness.writeFile.mock.calls[1]).toEqual([
      "note.md", expect.stringContaining("title: Newer\ntags: [draft]"), '"first"',
    ]);
    expect(harness.writeFile.mock.calls[1][1]).toContain("second");
    expect(harness.editor.document).toBe(liveDocument);
  });

  it("keeps newer source edits while a save is in flight", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    const response = deferred<{ etag: string }>();
    harness.writeFile.mockReturnValueOnce(response.promise);
    await mount("original");
    await input("Markdown source editor", "first");
    await advance();
    await input("Markdown source editor", "second");
    await act(async () => { response.resolve({ etag: "first" }); });
    expect(container.querySelector<HTMLTextAreaElement>('[aria-label="Markdown source editor"]')!.value).toBe("second");
    await advance();
    expect(harness.writeFile.mock.calls[1]).toEqual(["note.md", "second", '"first"']);
  });

  it.each([
    ["an in-flight autosave", "second"],
    ["its own request", 'title: "New title"'],
  ])(
    "Save & Close persists newer edits during %s before closing",
    async (saveKind, expectedContent) => {
      const response = deferred<{ etag: string }>();
      harness.writeFile.mockReturnValueOnce(response.promise);
      await mount();
      await editVisual("first");
      if (saveKind === "an in-flight autosave") {
        await advance();
        await editVisual("second");
      }
      let closing!: Promise<void>;
      await act(async () => { closing = saveRef.current!.save(); });
      if (saveKind === "its own request") await input("Page title", "New title");
      expect(onSaved).not.toHaveBeenCalled();
      await act(async () => { response.resolve({ etag: "first" }); await closing; });
      expect(harness.writeFile).toHaveBeenCalledTimes(2);
      expect(harness.writeFile.mock.calls[1][1]).toContain(expectedContent);
      expect(onSaved).toHaveBeenCalledExactlyOnceWith("note.md");
    },
  );

  it.each(["autosave", "waiting Save & Close"])(
    "does not schedule or write newer edits after unmount during %s",
    async (saveKind) => {
      const response = deferred<{ etag: string }>();
      harness.writeFile.mockReturnValueOnce(response.promise);
      await mount();
      await editVisual("first");
      let closing: Promise<void> | undefined;
      await advance();
      await editVisual("newer");
      if (saveKind === "waiting Save & Close") {
        await act(async () => { closing = saveRef.current!.save(); });
      }
      await advance();
      expect(harness.writeFile).toHaveBeenCalledTimes(1);
      await unmount();
      expect(vi.getTimerCount()).toBe(0);
      await act(async () => { response.resolve({ etag: "first" }); await closing; });
      expect(vi.getTimerCount()).toBe(0);
      await advance(5000);
      expect(harness.writeFile).toHaveBeenCalledTimes(1);
      expect(onSaved).not.toHaveBeenCalled();
    },
  );

  it("does not close or start a saved-status timer after unmount during Save & Close", async () => {
    const response = deferred<{ etag: string }>();
    harness.writeFile.mockReturnValueOnce(response.promise);
    await mount();
    await editVisual("first");
    let closing!: Promise<void>;
    await act(async () => { closing = saveRef.current!.save(); });
    await unmount();
    await act(async () => { response.resolve({ etag: "first" }); await closing; });
    expect(vi.getTimerCount()).toBe(0);
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(onSaved).not.toHaveBeenCalled();
  });

  it("does not start a write if serialization finishes after unmount", async () => {
    const markdown = deferred<string>();
    await mount();
    // After mount: loading serializes once to record the merge baseline.
    harness.editor.blocksToMarkdownLossy.mockReturnValueOnce(markdown.promise);
    await editVisual("first");
    let closing!: Promise<void>;
    await act(async () => { closing = saveRef.current!.save(); });
    expect(harness.writeFile).not.toHaveBeenCalled();
    await unmount();
    await act(async () => { markdown.resolve("first"); await closing; });
    expect(harness.writeFile).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
    expect(onSaved).not.toHaveBeenCalled();
  });

  it.each(["success", "failure"])(
    "ignores a stale save %s after the path changes without remounting",
    async (outcome) => {
      const response = deferred<{ etag: string }>();
      harness.writeFile.mockReturnValueOnce(response.promise);
      await mount();
      await editVisual("old document");
      await advance();
      let closing!: Promise<void>;
      await act(async () => { closing = saveRef.current!.save(); });
      await mount("new document", "new.md", '\"new-initial\"');
      await editVisual("new edit");
      await act(async () => {
        if (outcome === "success") response.resolve({ etag: "stale" });
        else response.reject(new Error("stale failure"));
        await closing;
      });
      expect(container.querySelector('[role="status"]')!.textContent).toContain("Unsaved");
      expect(onSaved).not.toHaveBeenCalled();
      await advance();
      expect(harness.writeFile).toHaveBeenCalledTimes(2);
      expect(harness.writeFile.mock.calls[1]).toEqual(["new.md", "new edit", '\"new-initial\"']);
    },
  );

  it("does not clear the new document's saving state or in-flight save when an old response arrives", async () => {
    const oldResponse = deferred<{ etag: string }>();
    const newResponse = deferred<{ etag: string }>();
    harness.writeFile.mockReturnValueOnce(oldResponse.promise).mockReturnValueOnce(newResponse.promise);
    await mount();
    await editVisual("old edit");
    await advance();
    await mount("new document", "new.md", '\"new-initial\"');
    await editVisual("new first edit");
    await advance();
    expect(harness.writeFile).toHaveBeenCalledTimes(2);
    await act(async () => { oldResponse.resolve({ etag: "stale" }); });
    expect(container.querySelector('[role="status"]')!.textContent).toContain("Saving");
    expect(container.querySelector<HTMLButtonElement>('[aria-label="Save and close editor"]')!.disabled).toBe(true);
    await editVisual("new second edit");
    await advance();
    expect(harness.writeFile).toHaveBeenCalledTimes(2);
    await act(async () => { newResponse.resolve({ etag: "new-first" }); });
    await advance();
    expect(harness.writeFile.mock.calls[2]).toEqual(["new.md", "new second edit", '\"new-first\"']);
    expect(onSaved).not.toHaveBeenCalled();
  });

  it("does not switch modes with a stale snapshot if the user edits during Save & switch", async () => {
    const response = deferred<{ etag: string }>();
    harness.writeFile.mockReturnValueOnce(response.promise);
    await mount();
    await editVisual("first");
    await click("Switch to source editor mode");
    await click("Save & switch");
    await input("Frontmatter YAML", "title: Newer");
    await editVisual("second");
    const liveDocument = harness.editor.document;
    await act(async () => { response.resolve({ etag: "first" }); });
    expect(container.querySelector('[aria-label="Mock visual editor"]')).not.toBeNull();
    expect(harness.editor.document).toBe(liveDocument);
    expect(container.querySelector('[role="status"]')!.textContent).toContain("Unsaved");
    await advance();
    expect(harness.writeFile.mock.calls[1][1]).toContain("title: Newer");
    expect(harness.writeFile.mock.calls[1][1]).toContain("second");
  });

  it("uses the saved snapshot when intentionally discarding newer visual edits", async () => {
    await mount();
    await editVisual("saved body");
    await input("Frontmatter YAML", "title: Saved");
    await advance();
    await editVisual("discarded body");
    await input("Frontmatter YAML", "title: Discarded");
    await click("Switch to source editor mode");
    await click("Switch without saving");
    const source = container.querySelector<HTMLTextAreaElement>('[aria-label="Markdown source editor"]')!.value;
    expect(source).toContain("title: Saved");
    expect(source).toContain("saved body");
    expect(source).not.toContain("Discarded");
    expect(source).not.toContain("discarded body");
    await advance();
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
  });

  it("writes only the edited block, keeping the rest of the file and the title heading as they were", async () => {
    await mount("---\ntitle: T\n---\n\n# T\n\n- a\n- b\n\nPara\n");
    await editVisual("- a", "- b", "Para edited");
    await advance();
    expect(harness.writeFile.mock.calls[0][1]).toBe("---\ntitle: T\n---\n\n# T\n\n- a\n- b\n\nPara edited\n");
    // The next save merges onto what is now on disk.
    await editVisual("- a", "- b changed", "Para edited");
    await advance();
    expect(harness.writeFile.mock.calls[1][1]).toBe("---\ntitle: T\n---\n\n# T\n\n- a\n- b changed\n\nPara edited\n");
  });

  it("still parses source edits when intentionally switching to Visual", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    await mount("original");
    await input("Markdown source editor", "---\ntitle: New\n---\nchanged");
    await click("Switch to visual editor mode");
    await click("Save & switch");
    expect(harness.editor.tryParseMarkdownToBlocks).toHaveBeenLastCalledWith("changed");
    expect(harness.editor.document).toEqual([{ text: "changed" }]);
    expect(container.querySelector<HTMLInputElement>('[aria-label="Page title"]')!.value).toBe("New");
    await click("Switch to source editor mode");
    expect(container.querySelector<HTMLTextAreaElement>('[aria-label="Markdown source editor"]')!.value).toContain("changed");
  });
});

describe("live preview mode", () => {
  const sourceBox = () => container.querySelector<HTMLTextAreaElement>('[aria-label="Markdown source editor"]')!;

  it("switches between live and source with no dialog, keeping unsaved text", async () => {
    localStorage.setItem("kiwifs-editor-mode", "live");
    await mount("# Page\n\nBody\n");
    expect(sourceBox().dataset.live).toBe("true");
    await input("Markdown source editor", "# Page\n\nEdited\n");
    await click("Switch to source editor mode");
    expect(document.querySelector('[role="dialog"]')).toBeNull();
    expect(sourceBox().dataset.live).toBeUndefined();
    expect(sourceBox().value).toBe("# Page\n\nEdited\n");
    await click("Switch to live preview editor mode");
    expect(sourceBox().value).toBe("# Page\n\nEdited\n");
    expect(localStorage.getItem("kiwifs-editor-mode")).toBe("live");
    await advance();
    expect(harness.writeFile.mock.calls[0][1]).toBe("# Page\n\nEdited\n");
  });

  it("saves the loaded bytes untouched", async () => {
    localStorage.setItem("kiwifs-editor-mode", "live");
    const content = "---\r\ntitle: T\r\n---\r\n\r\n# T\r\n\r\n- a\r\n* b\r\n";
    await mount(content);
    await input("Page title", "T");
    await act(async () => { await saveRef.current!.save(); });
    expect(harness.writeFile.mock.calls[0][1]).toBe(content);
  });

  it("goes through the save dialog when switching to visual with unsaved text", async () => {
    localStorage.setItem("kiwifs-editor-mode", "live");
    await mount("Body\n");
    await input("Markdown source editor", "Edited\n");
    await click("Switch to visual editor mode");
    await click("Save & switch");
    expect(harness.writeFile.mock.calls[0][1]).toBe("Edited\n");
    expect(container.querySelector('[aria-label="Mock visual editor"]')).not.toBeNull();
  });

  it("saves before following a wiki link out of the editor", async () => {
    localStorage.setItem("kiwifs-editor-mode", "live");
    const onNavigate = vi.fn();
    await mount("Body\n", "note.md", '"initial"', onNavigate);
    await input("Markdown source editor", "Body [[other]]\n");
    const navigate = harness.sourceProps!.onNavigate as (path: string) => Promise<void>;
    await act(async () => { await navigate("other.md"); });
    expect(harness.writeFile).toHaveBeenCalledWith("note.md", "Body [[other]]\n", '"initial"');
    expect(onNavigate).toHaveBeenCalledWith("other.md");
  });

  it("uploads images pasted into the text editor next to the page", async () => {
    localStorage.setItem("kiwifs-editor-mode", "live");
    await mount("# Page\n", "notes/day.md");
    harness.uploadAsset.mockResolvedValue("/raw/notes/paste-20260623-143022.png");
    const upload = harness.sourceProps!.onUploadImage as (file: File) => Promise<string>;
    const file = new File(["png"], "paste-20260623-143022.png", { type: "image/png" });

    await expect(upload(file)).resolves.toBe("/raw/notes/paste-20260623-143022.png");
    expect(harness.uploadAsset).toHaveBeenCalledWith(file, "notes");
  });

  it("shows a failed image upload until it is dismissed", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    await mount("# Page\n");
    const report = harness.sourceProps!.onUploadError as (message: string) => void;
    await act(async () => report("Could not upload shot.png: File too large (max 100 MB)"));
    const alert = document.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain("Could not upload shot.png: File too large (max 100 MB)");
    await click("Dismiss");
    expect(document.querySelector('[role="alert"]')).toBeNull();
  });

  it("stores a clipboard image pasted in visual mode under a name of its own", async () => {
    await mount("Body\n", "notes/day.md");
    harness.uploadAsset.mockImplementation(async (file: File, dir: string) => `/raw/${dir}/${file.name}`);
    const upload = harness.blockNoteOptions!.uploadFile;

    const pasted = (await upload(new File(["png"], "image.png", { type: "image/png" }))) as {
      props: { url: string; name: string };
    };
    expect(pasted.props.name).toMatch(/^paste-\d{8}-\d{6}(-\d+)?\.png$/);
    expect(pasted.props.url).toBe(`/raw/notes/${pasted.props.name}`);
    expect((harness.uploadAsset.mock.calls[0][0] as File).name).toBe(pasted.props.name);

    await expect(upload(new File(["png"], "diagram.png", { type: "image/png" }))).resolves.toBe("/raw/notes/diagram.png");
  });

  it("reports an image upload that fails in visual mode", async () => {
    await mount("Body\n");
    harness.uploadAsset.mockRejectedValue(new Error("File too large (max 100 MB)"));
    await act(async () => {
      await expect(
        harness.blockNoteOptions!.uploadFile(new File(["png"], "huge.png", { type: "image/png" })),
      ).rejects.toThrow("File too large");
    });
    expect(document.querySelector('[role="alert"]')?.textContent).toContain(
      "Could not upload huge.png: File too large (max 100 MB)",
    );
  });

  it("toggles Vim keybindings and remembers the choice", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    await mount("Body\n");
    expect(harness.sourceProps!.vim).toBe(false);
    await click("Vim keybindings");
    expect(harness.sourceProps!.vim).toBe(true);
    expect(localStorage.getItem("kiwifs-editor-vim")).toBe("on");
  });
});

describe("changes made outside the editor", () => {
  const sourceBox = () => container.querySelector<HTMLTextAreaElement>('[aria-label="Markdown source editor"]')!;
  const banner = () => container.querySelector('[role="alert"]');
  const fileEvent = async (event: { op: string; path?: string; etag?: string }) => {
    await act(async () => { await harness.fileEvent!(event); });
  };

  it("takes an agent's write in place while the text editor has no unsaved edits", async () => {
    localStorage.setItem("kiwifs-editor-mode", "live");
    await mount("Body\n");
    harness.readFile.mockResolvedValueOnce({ content: "Body\n\nAdded by an agent\n", etag: '"agent"' });
    await fileEvent({ op: "write", path: "note.md", etag: "agent" });
    expect(sourceBox().value).toBe("Body\n\nAdded by an agent\n");
    expect(banner()).toBeNull();
    await input("Markdown source editor", "Body, edited\n\nAdded by an agent\n");
    await advance();
    expect(harness.writeFile.mock.calls[0][2]).toBe('"agent"');
  });

  it("asks before replacing unsaved edits, and reloads on request", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    await mount("Body\n");
    await input("Markdown source editor", "Mine\n");
    harness.readFile.mockResolvedValueOnce({ content: "Theirs\n", etag: '"theirs"' });
    await fileEvent({ op: "write", path: "note.md", etag: "theirs" });
    expect(banner()!.textContent).toContain("changed on disk");
    expect(sourceBox().value).toBe("Mine\n");
    await advance();
    expect(harness.writeFile).not.toHaveBeenCalled();
    await click("Reload");
    expect(sourceBox().value).toBe("Theirs\n");
    expect(banner()).toBeNull();
    expect(container.querySelector('[role="status"]')!.textContent).not.toContain("Unsaved");
  });

  it("keeps the user's text on request and saves it over the disk version", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    await mount("Body\n");
    await input("Markdown source editor", "Mine\n");
    harness.readFile.mockResolvedValueOnce({ content: "Theirs\n", etag: '"theirs"' });
    await fileEvent({ op: "write", path: "note.md", etag: "theirs" });
    await click("Keep mine");
    await advance();
    expect(harness.writeFile).toHaveBeenCalledWith("note.md", "Mine\n", '"theirs"');
  });

  it("always asks in visual mode, and reloads the blocks from the new file", async () => {
    await mount("Body\n");
    harness.readFile.mockResolvedValueOnce({ content: "New body\n", etag: '"theirs"' });
    await fileEvent({ op: "write", path: "note.md", etag: "theirs" });
    expect(banner()).not.toBeNull();
    await click("Reload");
    expect(harness.editor.tryParseMarkdownToBlocks).toHaveBeenLastCalledWith("New body\n");
  });

  it("clears the visual editor when the reloaded file is empty, so the old text is not saved back", async () => {
    await mount("Old body\n");
    harness.readFile.mockResolvedValueOnce({ content: "", etag: '"emptied"' });
    await fileEvent({ op: "write", path: "note.md", etag: "emptied" });
    await click("Reload");
    expect(harness.editor.document).toEqual([{ type: "paragraph" }]);
  });

  it("ignores the event for its own save", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    await mount("Body\n");
    await input("Markdown source editor", "Mine\n");
    await advance();
    harness.readFile.mockClear();
    await fileEvent({ op: "write", path: "note.md", etag: "saved" });
    expect(harness.readFile).not.toHaveBeenCalled();
    expect(banner()).toBeNull();
  });

  it("ignores other pages", async () => {
    await mount("Body\n");
    harness.readFile.mockClear();
    await fileEvent({ op: "write", path: "other.md", etag: "x" });
    expect(harness.readFile).not.toHaveBeenCalled();
  });

  it("shows a rejected save as a disk change rather than an error string", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    await mount("Body\n");
    harness.writeFile.mockRejectedValueOnce(Object.assign(new Error("409 Conflict: etag mismatch"), { status: 409 }));
    harness.readFile.mockResolvedValueOnce({ content: "Theirs\n", etag: '"theirs"' });
    await input("Markdown source editor", "Mine\n");
    await advance();
    expect(banner()!.textContent).toContain("before your edits were saved");
    expect(container.textContent).not.toContain("etag mismatch");
    await input("Markdown source editor", "Mine, more\n");
    await advance();
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
  });

  it("offers to save a page deleted on disk again", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    await mount("Body\n");
    await fileEvent({ op: "delete", path: "note.md" });
    expect(banner()!.textContent).toContain("deleted");
    await click("Keep mine");
    await advance();
    expect(harness.writeFile).toHaveBeenCalledWith("note.md", "Body\n", undefined);
  });

  it("saves dirty edits before unmount when flushOnUnmount is enabled", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    const onAutoSaved = vi.fn();
    await mount("Initial\n", "side.md", '"v1"', undefined, { flushOnUnmount: true, onAutoSaved });
    await input("Markdown source editor", "Edited before close\n");
    expect(harness.writeFile).not.toHaveBeenCalled();

    await unmount();
    await act(async () => { await Promise.resolve(); });
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(harness.writeFile).toHaveBeenCalledWith("side.md", "Edited before close\n", '"v1"');
    expect(onAutoSaved).toHaveBeenCalledWith("side.md");
  });

  it("saves dirty visual edits on unmount when flushOnUnmount is enabled", async () => {
    await mount("Initial\n", "side.md", '"v1"', undefined, { flushOnUnmount: true });
    await editVisual("Visual edit");
    expect(harness.writeFile).not.toHaveBeenCalled();

    await unmount();
    await act(async () => { await Promise.resolve(); });
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(harness.writeFile).toHaveBeenCalledWith("side.md", "Visual edit\n", '"v1"');
  });

  it("saveIfDirty writes once and avoids a duplicate write on subsequent unmount", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    const onAutoSaved = vi.fn();
    await mount("Initial\n", "side.md", '"v1"', undefined, { flushOnUnmount: true, onAutoSaved });
    await input("Markdown source editor", "Saved first\n");

    let ok = false;
    await act(async () => {
      ok = (await saveRef.current?.saveIfDirty?.()) ?? false;
    });
    expect(ok).toBe(true);
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(harness.writeFile).toHaveBeenCalledWith("side.md", "Saved first\n", '"v1"');

    await act(async () => { await saveRef.current!.saveIfDirty!(); });
    await unmount();
    await act(async () => { await Promise.resolve(); });
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(onAutoSaved).toHaveBeenCalledExactlyOnceWith("side.md");
  });

  it("refreshes once when two close attempts join a pending autosave", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    const onAutoSaved = vi.fn();
    const pending = deferred<{ etag: string }>();
    harness.writeFile.mockReturnValueOnce(pending.promise);
    await mount("Initial", "side.md", '"v0"', undefined, { flushOnUnmount: true, onAutoSaved });
    await input("Markdown source editor", "Mine");
    await advance();
    expect(harness.writeFile).toHaveBeenCalledTimes(1);

    await act(async () => {
      const first = saveRef.current!.saveIfDirty!();
      const second = saveRef.current!.saveIfDirty!();
      expect(onAutoSaved).not.toHaveBeenCalled();
      pending.resolve({ etag: "v1" });
      expect(await Promise.all([first, second])).toEqual([true, true]);
    });

    await unmount();
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(onAutoSaved).toHaveBeenCalledExactlyOnceWith("side.md");
  });

  it("keeps the split open when a newer edit conflicts during close", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    const first = deferred<{ etag: string }>();
    harness.writeFile
      .mockReturnValueOnce(first.promise)
      .mockRejectedValueOnce(Object.assign(new Error("409 Conflict"), { status: 409 }));
    const onAutoSaved = vi.fn();
    await mount("Initial", "side.md", '"v0"', undefined, { flushOnUnmount: true, onAutoSaved });
    harness.readFile.mockResolvedValueOnce({ content: "Theirs", etag: '"theirs"' });
    await input("Markdown source editor", "First");
    let closing!: Promise<boolean>;
    await act(async () => { closing = saveRef.current!.saveIfDirty!(); });
    await input("Markdown source editor", "Second");

    await act(async () => {
      first.resolve({ etag: "v1" });
      expect(await closing).toBe(false);
    });

    expect(harness.writeFile).toHaveBeenLastCalledWith("side.md", "Second", '"v1"');
    expect(banner()!.textContent).toContain("before your edits were saved");
    await unmount();
    expect(harness.writeFile).toHaveBeenCalledTimes(2);
    expect(onAutoSaved).not.toHaveBeenCalled();
  });

  it("saves newer Excalidraw edits before allowing the split to close", async () => {
    harness.isExcalidraw = true;
    const first = deferred<{ etag: string }>();
    harness.writeFile.mockReturnValueOnce(first.promise);
    const onAutoSaved = vi.fn();
    await mount("Initial", "sketch.md", '"v0"', undefined, { flushOnUnmount: true, onAutoSaved });
    await act(async () => { harness.excalidrawOnChange!("First"); });
    let closing!: Promise<boolean>;
    await act(async () => { closing = saveRef.current!.saveIfDirty!(); });
    await act(async () => { harness.excalidrawOnChange!("Second"); });

    await act(async () => {
      first.resolve({ etag: "v1" });
      expect(await closing).toBe(true);
    });

    expect(harness.writeFile).toHaveBeenLastCalledWith("sketch.md", "Second", '"v1"');
    await unmount();
    expect(harness.writeFile).toHaveBeenCalledTimes(2);
    expect(onAutoSaved).toHaveBeenCalledExactlyOnceWith("sketch.md");
  });

  it("does not recreate a deleted page when Save & Close has another edit to save", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    const first = deferred<{ etag: string }>();
    harness.writeFile.mockReturnValueOnce(first.promise);
    await mount("Initial", "side.md", '"initial"', undefined, { flushOnUnmount: true });
    await input("Markdown source editor", "First");
    await click("Save and close editor");
    await input("Markdown source editor", "Second");
    await fileEvent({ op: "delete", path: "side.md" });
    await act(async () => { first.resolve({ etag: "first" }); });
    await act(async () => { await saveRef.current!.save(); });
    await advance();

    expect(harness.writeFile).toHaveBeenCalledExactlyOnceWith("side.md", "First", '"initial"');
    expect(onSaved).not.toHaveBeenCalled();
    expect(banner()!.textContent).toContain("deleted");
    expect(sourceBox().value).toBe("Second");
    await click("Keep mine");
    await act(async () => { await saveRef.current!.save(); });
    expect(harness.writeFile).toHaveBeenLastCalledWith("side.md", "Second", undefined);
    expect(onSaved).toHaveBeenCalledExactlyOnceWith("side.md");
  });

  it("lets a split editor discard edits after a conflict reveals the page was deleted", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    await mount("Initial", "side.md", '"initial"', undefined, { flushOnUnmount: true });
    await input("Markdown source editor", "Mine");
    harness.writeFile.mockRejectedValueOnce(Object.assign(new Error("Conflict"), { status: 409 }));
    harness.readFile.mockRejectedValueOnce(Object.assign(new Error("Not Found"), { status: 404 }));
    await advance();

    expect(await saveRef.current!.saveIfDirty!()).toBe(false);
    await click("Discard edits");
    expect(await saveRef.current!.saveIfDirty!()).toBe(true);
    await unmount();
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(onSaved).not.toHaveBeenCalled();
  });

  it("does not clear a newer split deletion when an earlier file read returns", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    await mount("Initial", "side.md", '"initial"', undefined, { flushOnUnmount: true });
    const response = deferred<{ content: string; etag: string }>();
    harness.readFile.mockReturnValueOnce(response.promise);
    let pending!: Promise<void> | void;
    await act(async () => {
      pending = harness.fileEvent!({ op: "write", path: "side.md", etag: "prior" });
    });
    await fileEvent({ op: "delete", path: "side.md" });
    await act(async () => {
      response.resolve({ content: "Older", etag: '"prior"' });
      await pending;
    });

    expect(banner()?.textContent).toContain("deleted");
    expect(sourceBox().value).toBe("Initial");
    await input("Markdown source editor", "New edit");
    await act(async () => { expect(await saveRef.current!.saveIfDirty!()).toBe(false); });
    expect(harness.writeFile).not.toHaveBeenCalled();
  });

  it("keeps an older document's pending flush separate from a later discard", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    const first = deferred<{ etag: string }>();
    harness.writeFile.mockReturnValueOnce(first.promise);
    const oldSaved = vi.fn();
    const newSaved = vi.fn();
    await mount("Old", "old.md", '"v0"', undefined, { flushOnUnmount: true, onAutoSaved: oldSaved });
    await input("Markdown source editor", "First");
    await advance();
    await input("Markdown source editor", "Second");
    await mount("New", "new.md", '"new"', undefined, { flushOnUnmount: true, onAutoSaved: newSaved });
    saveRef.current!.discard!();
    await act(async () => { first.resolve({ etag: "v1" }); });

    expect(harness.writeFile).toHaveBeenLastCalledWith("old.md", "Second", '"v1"');
    expect(oldSaved).toHaveBeenCalledExactlyOnceWith("old.md");
    expect(newSaved).not.toHaveBeenCalled();
  });

  it("refreshes only once when Save & Close joins a pending split close", async () => {
    harness.isExcalidraw = true;
    const first = deferred<{ etag: string }>();
    harness.writeFile.mockReturnValueOnce(first.promise);
    const onAutoSaved = vi.fn();
    await mount("Initial", "side.md", '"v0"', undefined, { flushOnUnmount: true, onAutoSaved });
    await act(async () => { harness.excalidrawOnChange!("Mine"); });
    await act(async () => {
      const closing = saveRef.current!.saveIfDirty!();
      const manual = saveRef.current!.save();
      first.resolve({ etag: "v1" });
      await Promise.all([closing, manual]);
    });

    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(onSaved).toHaveBeenCalledExactlyOnceWith("side.md");
    expect(onAutoSaved).not.toHaveBeenCalled();
  });

  it("shares the rejected save while loading the conflict for a second close", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    const remote = deferred<{ content: string; etag: string }>();
    await mount("Initial", "side.md", '"v0"', undefined, { flushOnUnmount: true });
    harness.writeFile.mockRejectedValueOnce(Object.assign(new Error("Conflict"), { status: 409 }));
    harness.readFile.mockReturnValueOnce(remote.promise);
    await input("Markdown source editor", "Mine");
    let first!: Promise<boolean>;
    let second!: Promise<boolean>;
    await act(async () => { first = saveRef.current!.saveIfDirty!(); });
    await act(async () => { second = saveRef.current!.saveIfDirty!(); });
    await act(async () => {
      remote.resolve({ content: "Theirs", etag: '"theirs"' });
      expect(await Promise.all([first, second])).toEqual([false, false]);
    });
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(banner()!.textContent).toContain("before your edits were saved");
    expect(sourceBox().value).toBe("Mine");
  });

  it("discard cancels pending autosave and skips unmount flush", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    const onAutoSaved = vi.fn();
    await mount("Initial\n", "side.md", '"v1"', undefined, { flushOnUnmount: true, onAutoSaved });
    await input("Markdown source editor", "Deleted or moved\n");
    expect(harness.writeFile).not.toHaveBeenCalled();

    await act(async () => {
      saveRef.current?.discard?.();
    });
    await advance(5000);
    await unmount();
    await act(async () => { await Promise.resolve(); });

    expect(harness.writeFile).not.toHaveBeenCalled();
    expect(onAutoSaved).not.toHaveBeenCalled();
  });

  it("skips unmount flush when the active space changed before unmount", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    const onAutoSaved = vi.fn();
    harness.space = "alpha";
    harness.spaceEpoch = 1;
    await mount("Initial\n", "side.md", '"v1"', undefined, { flushOnUnmount: true, onAutoSaved });
    await input("Markdown source editor", "Unsaved in alpha\n");

    // Simulate switching space before React unmounts the split editor.
    harness.space = "beta";
    harness.spaceEpoch = 2;

    await unmount();
    await act(async () => { await Promise.resolve(); });

    expect(harness.writeFile).not.toHaveBeenCalled();
    expect(onAutoSaved).not.toHaveBeenCalled();
  });

  it("aborts an in-progress save if the active space changes during serialization", async () => {
    const markdown = deferred<string>();
    harness.space = "alpha";
    harness.spaceEpoch = 1;
    await mount("Initial\n", "side.md", '"v1"', undefined, { flushOnUnmount: true });
    harness.editor.blocksToMarkdownLossy.mockReturnValueOnce(markdown.promise);
    await editVisual("Edited in alpha");

    let saving!: Promise<boolean>;
    await act(async () => {
      saving = saveRef.current!.saveIfDirty!();
    });
    harness.space = "beta";
    harness.spaceEpoch = 2;

    let ok = true;
    await act(async () => {
      markdown.resolve("Edited in alpha\n");
      ok = await saving;
    });
    expect(ok).toBe(false);
    expect(harness.writeFile).not.toHaveBeenCalled();
  });

  it("does not fire a hidden retry write when a save error unmounts the editor", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    const onAutoSaved = vi.fn();
    harness.writeFile
      .mockRejectedValueOnce(new Error("temporary 500"))
      .mockResolvedValueOnce({ etag: "v2" });
    await mount("Initial\n", "side.md", '"v1"', undefined, { flushOnUnmount: true, onAutoSaved });
    await input("Markdown source editor", "Fails once\n");
    await advance();
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(container.textContent).toContain("temporary 500");

    await unmount();
    await act(async () => { await Promise.resolve(); });
    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(onAutoSaved).not.toHaveBeenCalled();
  });

  it("excalidraw unmount flush waits for an in-flight save and reuses its updated ETag", async () => {
    harness.isExcalidraw = true;
    harness.space = "alpha";
    harness.spaceEpoch = 1;

    const firstSave = deferred<{ etag: string }>();
    harness.writeFile
      .mockReturnValueOnce(firstSave.promise)
      .mockResolvedValueOnce({ etag: "v2" });
    const onAutoSaved = vi.fn();
    await mount("excalidraw-v0", "sketch.md", '"v0"', undefined, { flushOnUnmount: true, onAutoSaved });
    await act(async () => { harness.excalidrawOnChange!("excalidraw-v1"); });
    let pendingSave!: Promise<boolean>;
    await act(async () => { pendingSave = saveRef.current!.saveIfDirty!(); });
    expect(harness.writeFile).toHaveBeenCalledTimes(1);

    await act(async () => { harness.excalidrawOnChange!("excalidraw-v2"); });
    await unmount();
    expect(harness.writeFile).toHaveBeenCalledTimes(1);

    await act(async () => {
      firstSave.resolve({ etag: "v1" });
      await pendingSave;
      await Promise.resolve();
    });
    expect(harness.writeFile).toHaveBeenCalledTimes(2);
    expect(harness.writeFile).toHaveBeenLastCalledWith("sketch.md", "excalidraw-v2", '"v1"');
    expect(onAutoSaved).toHaveBeenCalledWith("sketch.md");
  });

  it("flushes with the disk ETag accepted via Keep mine after an earlier save", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    harness.writeFile.mockResolvedValueOnce({ etag: "v1" });
    await mount("Initial", "side.md", '"v0"', undefined, { flushOnUnmount: true });
    await input("Markdown source editor", "First");
    await advance();
    await input("Markdown source editor", "Mine");
    harness.readFile.mockResolvedValueOnce({ content: "Theirs", etag: '"v2"' });
    await fileEvent({ op: "write", path: "side.md", etag: "v2" });
    await click("Keep mine");
    await unmount();

    expect(harness.writeFile).toHaveBeenCalledTimes(2);
    expect(harness.writeFile).toHaveBeenLastCalledWith("side.md", "Mine", '"v2"');
  });

  it("does not retry a conflicting write after a newer edit and unmount", async () => {
    localStorage.setItem("kiwifs-editor-mode", "source");
    const saving = deferred<{ etag: string }>();
    const onAutoSaved = vi.fn();
    harness.writeFile.mockReturnValueOnce(saving.promise);
    await mount("Initial", "side.md", '"v0"', undefined, { flushOnUnmount: true, onAutoSaved });
    await input("Markdown source editor", "First");
    await advance();
    await input("Markdown source editor", "Second");
    await unmount();
    await act(async () => {
      saving.reject(Object.assign(new Error("Conflict"), { status: 409 }));
    });

    expect(harness.writeFile).toHaveBeenCalledTimes(1);
    expect(onAutoSaved).not.toHaveBeenCalled();
  });

  it("flushes an Excalidraw undo to the original bytes after the in-flight edit lands", async () => {
    harness.isExcalidraw = true;
    const first = deferred<{ etag: string }>();
    harness.writeFile.mockReturnValueOnce(first.promise);
    await mount("Original", "sketch.md", '"v0"', undefined, { flushOnUnmount: true });
    await act(async () => { harness.excalidrawOnChange!("Changed"); });
    let closing!: Promise<boolean>;
    await act(async () => { closing = saveRef.current!.saveIfDirty!(); });
    await act(async () => { harness.excalidrawOnChange!("Original"); });
    await unmount();
    expect(harness.writeFile).toHaveBeenCalledTimes(1);

    await act(async () => {
      first.resolve({ etag: "v1" });
      await closing;
    });
    expect(harness.writeFile).toHaveBeenCalledTimes(2);
    expect(harness.writeFile).toHaveBeenLastCalledWith("sketch.md", "Original", '"v1"');
  });

  it("keeps a late Excalidraw flush from changing the next document's ETag", async () => {
    harness.isExcalidraw = true;
    const flush = deferred<{ etag: string }>();
    harness.writeFile.mockReturnValueOnce(flush.promise);
    await mount("Old", "old.md", '"old"', undefined, { flushOnUnmount: true });
    await act(async () => { harness.excalidrawOnChange!("Old edit"); });
    await mount("New", "new.md", '"new"', undefined, { flushOnUnmount: true });
    expect(harness.writeFile).toHaveBeenCalledWith("old.md", "Old edit", '"old"');
    await act(async () => { flush.resolve({ etag: "old-edit" }); });
    await act(async () => { harness.excalidrawOnChange!("New edit"); });
    await act(async () => { await saveRef.current!.saveIfDirty!(); });

    expect(harness.writeFile).toHaveBeenCalledTimes(2);
    expect(harness.writeFile).toHaveBeenLastCalledWith("new.md", "New edit", '"new"');
  });

  it("excalidraw discard suppresses unmount flush", async () => {
    harness.isExcalidraw = true;
    await mount("excalidraw-v0", "sketch.md", '"v0"', undefined, { flushOnUnmount: true });
    await act(async () => { harness.excalidrawOnChange!("discard-me"); });
    await act(async () => { saveRef.current?.discard?.(); });
    await unmount();
    await act(async () => { await Promise.resolve(); });
    expect(harness.writeFile).not.toHaveBeenCalled();
  });

  it("excalidraw skips unmount flush when the active space changed", async () => {
    harness.isExcalidraw = true;
    harness.space = "alpha";
    harness.spaceEpoch = 1;
    await mount("excalidraw-v0", "sketch.md", '"v0"', undefined, { flushOnUnmount: true });
    await act(async () => { harness.excalidrawOnChange!("wrong-space"); });
    harness.space = "beta";
    harness.spaceEpoch = 2;
    await unmount();
    await act(async () => { await Promise.resolve(); });
    expect(harness.writeFile).not.toHaveBeenCalled();
  });
});
