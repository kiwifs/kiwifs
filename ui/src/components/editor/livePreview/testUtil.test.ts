// @vitest-environment happy-dom
import { syntaxTree } from "@codemirror/language";
import { describe, expect, it } from "vitest";
import { listDecorations } from "./lists";
import { taskDecorations } from "./tasks";
import { decorations, stateOf } from "./testUtil";

describe("stateOf", () => {
  // Longer than CodeMirror's initial parse viewport even on a fast machine.
  const intro = "A paragraph.\n\n".repeat(500);

  it("exposes decorations beyond the initial viewport", () => {
    const state = stateOf(intro + "- [x] done");
    expect(syntaxTree(state).length).toBe(state.doc.length);
    expect(decorations(state, taskDecorations).map((d) => d.text)).toEqual(["- [x]"]);
  });

  it("keeps the caret when completing a partial parse", () => {
    const state = stateOf(intro + "‸- first\n- second");
    expect(state.selection.main.head).toBe(intro.length);
    expect(decorations(state, listDecorations).map((d) => d.from)).toEqual([intro.length + "- first\n".length]);
  });
});
