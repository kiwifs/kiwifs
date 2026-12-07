import { describe, expect, it } from "vitest";
import { isSafeToken } from "./kiwiTheme";
import { presets } from "../themes";

describe("isSafeToken", () => {
  it("rejects values that break out of the declaration or load resources", () => {
    for (const v of [
      "red; } body { display:none",
      "red}input[value^=a]{background:red",
      "url(https://evil.example/x)",
      "URL (https://evil.example/x)",
      "image-set('x.png' 1x)",
      "@import 'x'",
      "red /* x */",
      "\\75 rl(x)",
      "</style><script>alert(1)</script>",
    ]) {
      expect(isSafeToken("background", v), v).toBe(false);
    }
    expect(isSafeToken("bg;x", "red")).toBe(false);
    expect(isSafeToken("background", 5)).toBe(false);
  });

  it("accepts the values the presets use", () => {
    expect(isSafeToken("primary", "oklch(0.6 0.2 250)")).toBe(true);
    expect(isSafeToken("font-sans", '"Inter", ui-sans-serif, system-ui')).toBe(true);
    expect(isSafeToken("radius", "0.625rem")).toBe(true);
    for (const t of presets) {
      for (const tokens of [t.light, t.dark]) {
        for (const [k, v] of Object.entries(tokens ?? {})) {
          expect(isSafeToken(k, v), `${t.id} ${k}: ${v}`).toBe(true);
        }
      }
    }
  });
});
