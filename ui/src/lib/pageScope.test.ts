import { beforeEach, describe, expect, it, vi } from "vitest";

// The scope is module state; each test starts from a fresh copy of it and of
// the stores it clears.
let scope: typeof import("./pageScope");
let vars: typeof import("./pageVars");
let data: typeof import("./pageData");

beforeEach(async () => {
  vi.resetModules();
  scope = await import("./pageScope");
  vars = await import("./pageVars");
  data = await import("./pageData");
});

describe("page scope", () => {
  it("clears page state when another page is entered", () => {
    const pane = {};
    scope.enterPageScope(pane, "a.md");
    vars.setPageVar("n", 3);
    data.registerPageData("rows", [{ id: 1 }], ["id"]);

    scope.enterPageScope(pane, "b.md");
    expect(vars.getPageVar("n")).toBeUndefined();
    expect(data.getPageData("rows")).toBeUndefined();
  });

  it("keeps it when the same page mounts again", () => {
    const page = {};
    scope.enterPageScope(page, "a.md");
    vars.setPageVar("n", 3);
    scope.leavePageScope(page);

    scope.enterPageScope({}, "a.md");
    expect(vars.getPageVar("n")).toBe(3);
  });

  it("keeps both pages' state while a split view shows two", () => {
    const main = {};
    const side = {};
    scope.enterPageScope(main, "a.md");
    vars.setPageVar("fromA", 1);
    scope.enterPageScope(side, "b.md");
    expect(vars.getPageVar("fromA")).toBe(1);
    vars.setPageVar("fromB", 2);

    // The main pane moves on; the side pane's widgets will not register again.
    scope.leavePageScope(main);
    scope.enterPageScope(main, "c.md");
    expect(vars.getPageVar("fromB")).toBe(2);
  });

  it("hands the state to the page left on screen when the split closes", () => {
    const main = {};
    const side = {};
    scope.enterPageScope(main, "a.md");
    scope.enterPageScope(side, "b.md");
    vars.setPageVar("n", 5);
    scope.leavePageScope(side);

    // Closing the editor remounts the main page.
    scope.leavePageScope(main);
    const remounted = {};
    scope.enterPageScope(remounted, "a.md");
    expect(vars.getPageVar("n")).toBe(5);

    scope.enterPageScope(remounted, "c.md");
    expect(vars.getPageVar("n")).toBeUndefined();
  });
});
