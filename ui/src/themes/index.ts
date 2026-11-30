import type { KiwiThemeOverrides } from "../lib/kiwiTheme";

import kiwi from "./kiwi.json";
import neutral from "./neutral.json";
import ocean from "./ocean.json";
import sunset from "./sunset.json";
import forest from "./forest.json";

export interface ThemePreset {
  id?: string;
  name: string;
  description: string;
  light?: Record<string, string>;
  dark?: Record<string, string>;
  source?: "builtin" | "workspace";
}

export interface ThemePresetError {
  file: string;
  error: string;
}

export const presets: ThemePreset[] = [kiwi, neutral, ocean, sunset, forest].map((p) => ({
  ...p,
  id: p.name.toLowerCase(),
  source: "builtin" as const,
}));

export function presetId(preset: ThemePreset): string {
  return (preset.id || preset.name).trim().toLowerCase();
}

export function presetToOverrides(preset: ThemePreset): KiwiThemeOverrides {
  return { light: preset.light, dark: preset.dark };
}

export function isPresetAllowed(
  preset: ThemePreset,
  allowedPresets?: string[] | null,
): boolean {
  if (allowedPresets == null) return true;
  const id = presetId(preset);
  const name = preset.name.trim().toLowerCase();
  const isDefaultKiwi = id === "kiwi" && preset.source !== "workspace";
  for (const raw of allowedPresets) {
    const a = raw.trim().toLowerCase();
    if (!a) continue;
    if (a === id || a === name) return true;
    if (isDefaultKiwi && a === "default") return true;
  }
  return false;
}

export function mergePresets(
  builtinPresets: ThemePreset[],
  workspacePresets: ThemePreset[],
  allowedPresets?: string[] | null,
): ThemePreset[] {
  const merged: ThemePreset[] = builtinPresets.map((p) => ({
    ...p,
    id: presetId(p),
    source: p.source ?? "builtin",
  }));

  for (const wp of workspacePresets) {
    const normalized: ThemePreset = {
      ...wp,
      id: presetId(wp),
      description: wp.description ?? "",
      source: "workspace",
    };
    const existingIdx = merged.findIndex(
      (p) =>
        presetId(p) === normalized.id ||
        p.name.toLowerCase() === normalized.name.toLowerCase(),
    );
    if (existingIdx >= 0) {
      merged[existingIdx] = normalized;
    } else {
      merged.push(normalized);
    }
  }

  return merged.filter((p) => isPresetAllowed(p, allowedPresets));
}

export function findPreset(
  name: string,
  list: ThemePreset[] = presets,
): ThemePreset | undefined {
  const target = name.trim().toLowerCase();
  if (!target) return undefined;
  const exact = list.find(
    (p) => presetId(p) === target || p.name.toLowerCase() === target,
  );
  if (exact) return exact;
  if (target === "default") {
    return list.find((p) => presetId(p) === "kiwi");
  }
  return undefined;
}

function isTokenRecord(val: unknown): val is Record<string, string> {
  if (typeof val !== "object" || val === null || Array.isArray(val)) {
    return false;
  }
  for (const v of Object.values(val as Record<string, unknown>)) {
    if (typeof v !== "string") return false;
  }
  return true;
}

export function validateThemePresetJSON(
  raw: string,
):
  | { ok: true; data: KiwiThemeOverrides & { name?: string; description?: string } }
  | { ok: false; error: string } {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch (err) {
    return {
      ok: false,
      error: `Invalid JSON: ${err instanceof Error ? err.message : "parse error"}`,
    };
  }
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    return { ok: false, error: "Theme preset JSON must be an object." };
  }
  const obj = parsed as Record<string, unknown>;
  if (obj.light !== undefined && !isTokenRecord(obj.light)) {
    return { ok: false, error: 'Theme preset "light" must be an object of string token values.' };
  }
  if (obj.dark !== undefined && !isTokenRecord(obj.dark)) {
    return { ok: false, error: 'Theme preset "dark" must be an object of string token values.' };
  }
  const light = obj.light as Record<string, string> | undefined;
  const dark = obj.dark as Record<string, string> | undefined;
  const lightCount = light ? Object.keys(light).length : 0;
  const darkCount = dark ? Object.keys(dark).length : 0;
  if (lightCount === 0 && darkCount === 0) {
    return {
      ok: false,
      error: 'Theme preset must define at least one token in "light" or "dark".',
    };
  }
  return {
    ok: true,
    data: {
      name: typeof obj.name === "string" ? obj.name : undefined,
      description: typeof obj.description === "string" ? obj.description : undefined,
      light,
      dark,
    },
  };
}
