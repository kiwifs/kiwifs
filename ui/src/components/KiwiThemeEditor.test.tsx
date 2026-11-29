// @vitest-environment happy-dom

import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { KiwiThemeEditor } from "./KiwiThemeEditor";
import { api } from "../lib/api";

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
});
