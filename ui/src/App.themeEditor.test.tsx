// @vitest-environment happy-dom

import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import App from "./App";
import { api } from "./lib/api";
import { useUIConfigStore } from "./lib/uiConfigStore";

class StubEventSource {
  onerror: (() => void) | null = null;
  addEventListener() {}
  removeEventListener() {}
  close() {}
}

let container: HTMLDivElement;
let root: Root;

function mockAppApis(opts: { themeLocked: boolean }) {
  vi.spyOn(api, "listSpaces").mockResolvedValue({ spaces: [{ name: "default" }] } as never);
  vi.spyOn(api, "tree").mockResolvedValue({
    name: "root",
    path: "",
    isDir: true,
    children: [],
  } as never);
  vi.spyOn(api, "getUIConfig").mockResolvedValue({
    branding: { name: "KiwiFS", welcomeTitle: "Welcome", welcomeMessage: "Hello", hasCustomLogo: false },
    features: {},
    themeLocked: opts.themeLocked,
    sidebar: {},
  } as never);
  vi.spyOn(api, "getPreferences").mockResolvedValue({} as never);
  vi.spyOn(api, "putPreferences").mockResolvedValue({} as never);
  vi.spyOn(api, "getKeybindings").mockResolvedValue({} as never);
  vi.spyOn(api, "getTheme").mockResolvedValue({});
  vi.spyOn(api, "getCustomCSS").mockResolvedValue("");
  vi.spyOn(api, "putTheme").mockResolvedValue({});
  vi.spyOn(api, "publishedPages").mockResolvedValue({ pages: [] } as never);
  vi.spyOn(api, "getThemePresets").mockResolvedValue({
    presets: [
      {
        id: "corporate-light",
        name: "Corporate Light",
        description: "Brand light scheme",
        light: { primary: "hsl(210 90% 45%)", background: "hsl(0 0% 100%)" },
        dark: { primary: "hsl(210 90% 60%)", background: "hsl(220 20% 10%)" },
        source: "workspace",
      },
    ],
    allowedPresets: ["default", "corporate-light"],
    errors: [],
  });
}

async function flush() {
  for (let i = 0; i < 4; i++) {
    await act(async () => {
      await Promise.resolve();
    });
  }
}

async function openThemeEditor() {
  const trigger = container.querySelector('button[aria-label="Theme editor"]') as HTMLButtonElement;
  await act(async () => {
    trigger.click();
  });
  await flush();
}

function setInputValue(input: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!;
  setter.call(input, value);
  input.dispatchEvent(new Event("input", { bubbles: true }));
}

beforeEach(() => {
  (globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;
  (globalThis as Record<string, unknown>).EventSource = StubEventSource;
  if (!window.matchMedia) {
    Object.defineProperty(window, "matchMedia", {
      writable: true,
      value: () => ({
        matches: false,
        addEventListener: () => {},
        removeEventListener: () => {},
      }),
    });
  }
  localStorage.clear();
  document.documentElement.classList.remove("dark");
  document.getElementById("kiwi-theme-overrides")?.remove();
  useUIConfigStore.setState({ themeLocked: false, loaded: false });
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
});

afterEach(() => {
  act(() => root.unmount());
  container.remove();
  document.getElementById("kiwi-theme-overrides")?.remove();
  useUIConfigStore.setState({ themeLocked: false, loaded: false });
  vi.restoreAllMocks();
});

describe("App theme editor integration", () => {
  it("opens the theme editor from the toolbar, applies allowed workspace presets, persists selection, and closes on Escape", async () => {
    mockAppApis({ themeLocked: false });
    await useUIConfigStore.getState().load();

    await act(async () => {
      root.render(<App />);
    });
    await flush();

    const trigger = container.querySelector('button[aria-label="Theme editor"]') as HTMLButtonElement | null;
    expect(trigger).not.toBeNull();

    await act(async () => {
      trigger!.click();
    });
    await flush();

    const presetButtons = Array.from(
      container.querySelectorAll('[data-testid="theme-preset-list"] button'),
    ).map((el) => el.getAttribute("data-preset-id"));
    expect(presetButtons).toEqual(["kiwi", "corporate-light"]);

    const corpBtn = container.querySelector('[data-preset-id="corporate-light"]') as HTMLButtonElement;
    await act(async () => {
      corpBtn.click();
    });

    expect(localStorage.getItem("kiwifs-preset")).toBe("corporate-light");
    expect(api.putTheme).toHaveBeenCalledWith(
      expect.objectContaining({ preset: "corporate-light" }),
    );
    expect(document.getElementById("kiwi-theme-overrides")?.textContent).toContain(
      "--primary: hsl(210 90% 45%);",
    );

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    });
    expect(container.querySelector('[data-testid="theme-preset-list"]')).toBeNull();
  });

  it("closes the theme editor on back/forward navigation", async () => {
    mockAppApis({ themeLocked: false });
    await useUIConfigStore.getState().load();
    await act(async () => {
      root.render(<App />);
    });
    await flush();

    await openThemeEditor();
    expect(container.querySelector('[data-testid="theme-preset-list"]')).not.toBeNull();

    await act(async () => {
      window.dispatchEvent(new PopStateEvent("popstate"));
    });
    expect(container.querySelector('[data-testid="theme-preset-list"]')).toBeNull();
  });

  it("drops unsaved token edits when the editor closes", async () => {
    mockAppApis({ themeLocked: false });
    await useUIConfigStore.getState().load();
    await act(async () => {
      root.render(<App />);
    });
    await flush();

    await openThemeEditor();
    const input = container.querySelector("input.font-mono.h-8") as HTMLInputElement;
    expect(input).not.toBeNull();
    await act(async () => {
      setInputValue(input, "123px");
    });
    expect(document.getElementById("kiwi-theme-overrides")?.textContent).toContain("123px");

    const close = container.querySelector('button[aria-label="Close theme editor"]') as HTMLButtonElement;
    await act(async () => {
      close.click();
    });
    expect(container.querySelector('[data-testid="theme-preset-list"]')).toBeNull();
    expect(document.getElementById("kiwi-theme-overrides")?.textContent ?? "").not.toContain("123px");
    expect(api.putTheme).not.toHaveBeenCalled();
  });

  it("reset keeps the current preset instead of switching to Kiwi", async () => {
    mockAppApis({ themeLocked: false });
    localStorage.setItem("kiwifs-preset", "corporate-light");
    await useUIConfigStore.getState().load();
    await act(async () => {
      root.render(<App />);
    });
    await flush();

    await openThemeEditor();
    const reset = Array.from(container.querySelectorAll("button")).find(
      (b) => b.textContent?.trim() === "Reset",
    ) as HTMLButtonElement | undefined;
    expect(reset).toBeDefined();
    await act(async () => {
      reset!.click();
    });
    expect(localStorage.getItem("kiwifs-preset")).toBe("corporate-light");
    expect(api.putTheme).toHaveBeenCalledWith(expect.objectContaining({ preset: "corporate-light" }));
  });

  it("hides the theme editor toolbar button when theme_locked is true", async () => {
    mockAppApis({ themeLocked: true });
    await useUIConfigStore.getState().load();

    await act(async () => {
      root.render(<App />);
    });
    await flush();

    expect(container.querySelector('button[aria-label="Theme editor"]')).toBeNull();
    expect(container.querySelector('[data-testid="theme-preset-list"]')).toBeNull();
  });

  it("closes an open theme editor if themeLocked transitions to true", async () => {
    mockAppApis({ themeLocked: false });
    await useUIConfigStore.getState().load();

    await act(async () => {
      root.render(<App />);
    });
    await flush();

    const trigger = container.querySelector('button[aria-label="Theme editor"]') as HTMLButtonElement;
    await act(async () => {
      trigger.click();
    });
    await flush();
    expect(container.querySelector('[data-testid="theme-preset-list"]')).not.toBeNull();

    await act(async () => {
      useUIConfigStore.setState({ themeLocked: true });
    });
    expect(container.querySelector('button[aria-label="Theme editor"]')).toBeNull();
    expect(container.querySelector('[data-testid="theme-preset-list"]')).toBeNull();
  });
});
