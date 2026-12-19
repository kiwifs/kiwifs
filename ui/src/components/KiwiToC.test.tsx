// @vitest-environment happy-dom

import { act, createRef } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DEFAULT_PAGE_SCOPE, PageScopeContext, SPLIT_PAGE_SCOPE } from "@kw/lib/pageScope";
import { KiwiToC } from "./KiwiToC";

let host: HTMLDivElement;
let root: Root;

beforeEach(() => {
  (globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;
  host = document.createElement("div");
  document.body.appendChild(host);
  root = createRoot(host);
  history.replaceState(null, "", "/page/main.md");
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.restoreAllMocks();
});

describe("KiwiToC", () => {
  it("updates the URL hash when clicked in the primary pane", () => {
    const proseRef = createRef<HTMLDivElement>();
    const replaceSpy = vi.spyOn(history, "replaceState");

    act(() => {
      root.render(
        <PageScopeContext.Provider value={DEFAULT_PAGE_SCOPE}>
          <div ref={proseRef}>
            <h2 id="overview">Overview</h2>
          </div>
          <KiwiToC markdown={"## Overview\n"} containerRef={proseRef} />
        </PageScopeContext.Provider>,
      );
    });

    const heading = proseRef.current!.querySelector("#overview") as HTMLElement;
    const scrollSpy = vi.fn();
    heading.scrollIntoView = scrollSpy;

    const link = host.querySelector('a[href="#overview"]') as HTMLAnchorElement;
    act(() => {
      link.click();
    });

    expect(scrollSpy).toHaveBeenCalledTimes(1);
    expect(replaceSpy).toHaveBeenCalledWith(null, "", "#overview");
  });

  it("scrolls within the split pane without writing its heading into the URL hash", () => {
    const mainProse = document.createElement("div");
    const mainHeading = document.createElement("h2");
    mainHeading.id = "details";
    mainHeading.scrollIntoView = vi.fn();
    mainProse.appendChild(mainHeading);
    document.body.appendChild(mainProse);

    const splitProseRef = createRef<HTMLDivElement>();
    const replaceSpy = vi.spyOn(history, "replaceState");

    try {
      act(() => {
        root.render(
          <PageScopeContext.Provider value={SPLIT_PAGE_SCOPE}>
            <div ref={splitProseRef}>
              <h2 id="details">Details</h2>
            </div>
            <KiwiToC markdown={"## Details\n"} containerRef={splitProseRef} />
          </PageScopeContext.Provider>,
        );
      });

      const splitHeading = splitProseRef.current!.querySelector("#details") as HTMLElement;
      const splitScrollSpy = vi.fn();
      splitHeading.scrollIntoView = splitScrollSpy;

      const link = host.querySelector('a[href="#details"]') as HTMLAnchorElement;
      act(() => {
        link.click();
      });

      expect(splitScrollSpy).toHaveBeenCalledTimes(1);
      expect(mainHeading.scrollIntoView).not.toHaveBeenCalled();
      expect(replaceSpy).not.toHaveBeenCalled();
    } finally {
      mainProse.remove();
    }
  });
});
