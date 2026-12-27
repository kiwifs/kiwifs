import { beforeEach, describe, expect, it, vi } from "vitest";

// The scope is module state; each test starts from a fresh copy of it and of
// the stores it clears.
let scope: typeof import("./pageScope");
let vars: typeof import("./pageVars");
let data: typeof import("./pageData");
let clock: typeof import("@kw/widgets/playbackClock");

beforeEach(async () => {
  vi.resetModules();
  scope = await import("./pageScope");
  vars = await import("./pageVars");
  data = await import("./pageData");
  clock = await import("@kw/widgets/playbackClock");
});

describe("page scope", () => {
  it("clears page state when another page is entered", () => {
    const pane = {};
    scope.enterPageScope(pane, "a.md");
    vars.setPageVar("n", 3);
    data.registerPageData("rows", [{ id: 1 }], ["id"]);
    clock.joinClock("walk", "named", {}, 4);
    clock.seekClock("walk", 2);

    scope.enterPageScope(pane, "b.md");
    expect(vars.getPageVar("n")).toBeUndefined();
    expect(data.getPageData("rows")).toBeUndefined();
    expect(clock.hasClock("walk")).toBe(false);
  });

  it("keeps it when the same page mounts again", () => {
    const page = {};
    scope.enterPageScope(page, "a.md");
    vars.setPageVar("n", 3);
    scope.leavePageScope(page);

    scope.enterPageScope({}, "a.md");
    expect(vars.getPageVar("n")).toBe(3);
  });

  it("isolates main and split panes and clears the navigating pane without clashing", () => {
    const main = {};
    const side = {};
    scope.enterPageScope(main, "a.md");
    scope.enterPageScope(side, "b.md", scope.SPLIT_PAGE_SCOPE);

    // Same-named vars, data blocks and clocks stay isolated per pane.
    vars.setPageVar("n", 1);
    vars.setPageVar("n", 2, scope.SPLIT_PAGE_SCOPE);
    data.registerPageData("rows", [{ id: "main" }], ["id"], undefined);
    data.registerPageData("rows", [{ id: "split" }], ["id"], undefined, scope.SPLIT_PAGE_SCOPE);
    clock.joinClock("walk", "named", {}, 5);
    clock.seekClock("walk", 1);
    clock.joinClock("walk", "named", {}, 5, scope.SPLIT_PAGE_SCOPE);
    clock.seekClock("walk", 3, {}, scope.SPLIT_PAGE_SCOPE);

    expect(vars.getPageVar("n")).toBe(1);
    expect(vars.getPageVar("n", scope.SPLIT_PAGE_SCOPE)).toBe(2);
    expect(data.getPageData("rows")?.records).toEqual([{ id: "main" }]);
    expect(data.getPageData("rows", scope.SPLIT_PAGE_SCOPE)?.records).toEqual([{ id: "split" }]);
    expect(clock.clockSnapshot("walk").step).toBe(1);
    expect(clock.clockSnapshot("walk", scope.SPLIT_PAGE_SCOPE).step).toBe(3);
    // Secondary pane clocks do not claim URL hash keys.
    expect(clock.clockHashKey("walk", scope.SPLIT_PAGE_SCOPE)).toBeNull();

    // Navigating the main pane from A -> C clears A's state while keeping B's split state intact.
    scope.leavePageScope(main);
    scope.enterPageScope(main, "c.md");
    expect(vars.getPageVar("n")).toBeUndefined();
    expect(data.getPageData("rows")).toBeUndefined();
    expect(clock.hasClock("walk")).toBe(false);

    expect(vars.getPageVar("n", scope.SPLIT_PAGE_SCOPE)).toBe(2);
    expect(data.getPageData("rows", scope.SPLIT_PAGE_SCOPE)?.records).toEqual([{ id: "split" }]);
    expect(clock.clockSnapshot("walk", scope.SPLIT_PAGE_SCOPE).step).toBe(3);
  });

  it("clears the split scope when closed while keeping the remaining main pane state", () => {
    const main = {};
    const side = {};
    scope.enterPageScope(main, "a.md");
    scope.enterPageScope(side, "b.md", scope.SPLIT_PAGE_SCOPE);
    vars.setPageVar("n", 5);
    vars.setPageVar("n", 9, scope.SPLIT_PAGE_SCOPE);

    scope.clearPageScope(scope.SPLIT_PAGE_SCOPE);
    expect(vars.getPageVar("n", scope.SPLIT_PAGE_SCOPE)).toBeUndefined();
    expect(vars.getPageVar("n")).toBe(5);

    // Closing the editor remounts the main page on the same path and keeps its state.
    scope.leavePageScope(main);
    const remounted = {};
    scope.enterPageScope(remounted, "a.md");
    expect(vars.getPageVar("n")).toBe(5);

    scope.enterPageScope(remounted, "c.md");
    expect(vars.getPageVar("n")).toBeUndefined();
  });
});
