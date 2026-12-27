import { describe, expect, it } from "vitest";
import { snippetParts } from "./snippet";

describe("snippetParts", () => {
  it("keeps marks and treats everything else as text", () => {
    expect(snippetParts('a <img src=x onerror="alert(1)"> <mark>hit</mark> b')).toEqual([
      { text: 'a <img src=x onerror="alert(1)"> ', mark: false },
      { text: "hit", mark: true },
      { text: " b", mark: false },
    ]);
  });

  it("does not turn markup inside a mark into HTML", () => {
    expect(snippetParts("<mark><script>x</script></mark>")).toEqual([{ text: "<script>x</script>", mark: true }]);
  });

  it("decodes entities once so escaped snippets read normally", () => {
    expect(snippetParts("Q&amp;A &lt;b&gt;")).toEqual([{ text: "Q&A <b>", mark: false }]);
  });
});
