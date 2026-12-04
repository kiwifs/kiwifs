// @vitest-environment happy-dom

import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { KiwiThemeEditor } from "./KiwiThemeEditor";
import { useTheme } from "../hooks/useTheme";
import { api } from "../lib/api";
import { useUIConfigStore } from "../lib/uiConfigStore";

let container: HTMLDivElement;
let root: Root;

beforeEach(() => {
  (globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;
  localStorage.clear();
  document.documentElement.classList.remove("dark");
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
});

afterEach(() => {
  act(() => root.unmount());
  container.remove();
  vi.restoreAllMocks();
});

async function renderEditor() {
  await act(async () => {
    root.render(<KiwiThemeEditor onClose={() => {}} onPresetReset={() => {}} />);
  });
  await act(async () => {
    await Promise.resolve();
  });
}

describe("KiwiThemeEditor presets", () => {
  it("renders workspace presets alongside built-in presets and applies on click", async () => {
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
      allowedPresets: null,
      errors: [],
    });

    await renderEditor();

    const list = container.querySelector('[data-testid="theme-preset-list"]');
    expect(list).not.toBeNull();
    expect(list?.textContent).toContain("Kiwi");
    expect(list?.textContent).toContain("Corporate Light");
    expect(list?.textContent).toContain("Workspace");

    const btn = container.querySelector('[data-preset-id="corporate-light"]') as HTMLButtonElement;
    expect(btn).not.toBeNull();
    await act(async () => {
      btn.click();
    });

    const styleEl = document.getElementById("kiwi-theme-overrides");
    expect(styleEl?.textContent).toContain("--primary: hsl(210 90% 45%);");
  });

  it("filters displayed presets when allowedPresets is configured", async () => {
    vi.spyOn(api, "getThemePresets").mockResolvedValue({
      presets: [
        {
          id: "corporate-light",
          name: "Corporate Light",
          light: { primary: "hsl(210 90% 45%)" },
          source: "workspace",
        },
      ],
      allowedPresets: ["default", "corporate-light"],
      errors: [],
    });

    await renderEditor();

    const buttons = Array.from(
      container.querySelectorAll('[data-testid="theme-preset-list"] button'),
    ).map((el) => el.getAttribute("data-preset-id"));
    expect(buttons).toEqual(["kiwi", "corporate-light"]);
  });

  it("displays validation errors for invalid workspace preset JSON files", async () => {
    vi.spyOn(api, "getThemePresets").mockResolvedValue({
      presets: [],
      allowedPresets: null,
      errors: [{ file: "broken.json", error: "invalid JSON: unexpected end of JSON input" }],
    });

    await renderEditor();

    const alert = container.querySelector('[role="alert"]');
    expect(alert).not.toBeNull();
    expect(alert?.textContent).toContain("broken.json");
    expect(alert?.textContent).toContain("invalid JSON");
  });

  it("persists preset selection through useTheme across reloads and highlights activePreset", async () => {
    useUIConfigStore.setState({ themeLocked: false });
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
    vi.spyOn(api, "getTheme").mockResolvedValue({});
    vi.spyOn(api, "getCustomCSS").mockResolvedValue("");
    const putThemeSpy = vi.spyOn(api, "putTheme").mockResolvedValue({});
    const onPresetChange = vi.fn();

    function Harness() {
      const { preset, setPreset, presets, presetErrors } = useTheme({ onPresetChange });
      return (
        <KiwiThemeEditor
          activePreset={preset}
          presets={presets}
          presetErrors={presetErrors}
          onSelectPreset={setPreset}
          onClose={() => {}}
          onPresetReset={() => setPreset("kiwi")}
        />
      );
    }

    await act(async () => {
      root.render(<Harness />);
    });
    await act(async () => {
      await Promise.resolve();
    });

    const buttons = Array.from(
      container.querySelectorAll('[data-testid="theme-preset-list"] button'),
    ).map((el) => el.getAttribute("data-preset-id"));
    expect(buttons).toEqual(["kiwi", "corporate-light"]);

    const corpBtn = container.querySelector(
      '[data-preset-id="corporate-light"]',
    ) as HTMLButtonElement;
    await act(async () => {
      corpBtn.click();
    });

    expect(localStorage.getItem("kiwifs-preset")).toBe("corporate-light");
    expect(onPresetChange).toHaveBeenCalledWith("corporate-light");
    expect(putThemeSpy).toHaveBeenCalledWith(
      expect.objectContaining({ preset: "corporate-light" }),
    );
    expect(corpBtn.getAttribute("aria-pressed")).toBe("true");

    // Simulate reload: unmount, remove style tag, and remount fresh root.
    await act(async () => {
      root.unmount();
    });
    document.getElementById("kiwi-theme-overrides")?.remove();
    root = createRoot(container);

    await act(async () => {
      root.render(<Harness />);
    });
    await act(async () => {
      await Promise.resolve();
    });

    const reloadedBtn = container.querySelector(
      '[data-preset-id="corporate-light"]',
    ) as HTMLButtonElement;
    expect(reloadedBtn.getAttribute("aria-pressed")).toBe("true");
    const styleEl = document.getElementById("kiwi-theme-overrides");
    expect(styleEl?.textContent).toContain("--primary: hsl(210 90% 45%);");
  });
});
