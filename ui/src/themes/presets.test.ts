import { describe, expect, it } from "vitest";
import {
  presets,
  findPreset,
  mergePresets,
  validateThemePresetJSON,
  type ThemePreset,
} from "./index";

describe("theme presets", () => {
  it("keeps default built-in presets when no workspace config is set", () => {
    const merged = mergePresets(presets, [], null);
    expect(merged.map((p) => p.name)).toEqual(presets.map((p) => p.name));
    expect(merged.every((p) => p.source === "builtin")).toBe(true);
  });

  it("merges workspace presets alongside built-in presets", () => {
    const workspace: ThemePreset[] = [
      {
        id: "corporate-light",
        name: "Corporate Light",
        description: "Brand light",
        light: { primary: "hsl(210 90% 45%)" },
        dark: { primary: "hsl(210 90% 60%)" },
        source: "workspace",
      },
    ];
    const merged = mergePresets(presets, workspace, null);
    expect(merged.length).toBe(presets.length + 1);
    expect(merged[merged.length - 1]?.id).toBe("corporate-light");
    expect(findPreset("corporate-light", merged)?.name).toBe("Corporate Light");
  });

  it("filters presets when allowed_presets is set, including default alias for Kiwi", () => {
    const workspace: ThemePreset[] = [
      {
        id: "corporate-light",
        name: "Corporate Light",
        description: "",
        light: { primary: "hsl(210 90% 45%)" },
        source: "workspace",
      },
      {
        id: "corporate-dark",
        name: "Corporate Dark",
        description: "",
        dark: { primary: "hsl(210 90% 60%)" },
        source: "workspace",
      },
    ];
    const merged = mergePresets(presets, workspace, ["default", "corporate-light"]);
    expect(merged.map((p) => p.name)).toEqual(["Kiwi", "Corporate Light"]);
  });

  it("validates preset JSON and reports errors for invalid inputs", () => {
    expect(validateThemePresetJSON("{bad json").ok).toBe(false);
    expect(validateThemePresetJSON("[]").ok).toBe(false);
    expect(validateThemePresetJSON('{"name":"Empty"}').ok).toBe(false);
    expect(validateThemePresetJSON('{"light":{"primary":123}}').ok).toBe(false);

    const valid = validateThemePresetJSON(
      JSON.stringify({
        name: "Brand",
        light: { primary: "hsl(210 90% 45%)" },
      }),
    );
    expect(valid.ok).toBe(true);
  });
});
