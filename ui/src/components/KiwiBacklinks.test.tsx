// @vitest-environment happy-dom

import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { api, getPrimarySpace, setPrimarySpace } from "@kw/lib/api";
import { KiwiBacklinks } from "./KiwiBacklinks";

it("distinguishes identical paths in different spaces and keeps local navigation", async () => {
  const host = document.createElement("div");
  const root = createRoot(host);
  const previous = getPrimarySpace();
  const navigate = vi.fn();
  const path = "Notes/First steps.md";
  const fetchLinks = vi.spyOn(api, "backlinks").mockResolvedValue({
    path: "Index.md",
    backlinks: [
      { path, count: 1 },
      { path, count: 1, space: "R&D" },
      { path, count: 1, space: "Home" },
    ],
  });
  try {
    setPrimarySpace("Home");
    await act(async () => root.render(<KiwiBacklinks path="Index.md" onNavigate={navigate} />));
    expect(Array.from(host.querySelectorAll("a"), (a) => a.getAttribute("href"))).toEqual([
      "/s/R%26D/page/Notes/First%20steps.md",
      "/page/Notes/First%20steps.md",
    ]);
    expect(host.textContent).toContain("R&D/Notes/First steps.md");
    host.querySelector("button")!.click();
    expect(navigate).toHaveBeenCalledWith(path);
  } finally {
    act(() => root.unmount());
    fetchLinks.mockRestore();
    setPrimarySpace(previous);
  }
});
