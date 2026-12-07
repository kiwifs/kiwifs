export type SnippetPart = { text: string; mark: boolean };

const ENTITIES: Record<string, string> = { "&amp;": "&", "&lt;": "<", "&gt;": ">", "&quot;": '"', "&#39;": "'", "&#34;": '"' };

// Search snippets are page text with <mark> around query hits. They are
// split into plain-text parts so page content is never parsed as HTML.
export function snippetParts(snippet: string): SnippetPart[] {
  const parts: SnippetPart[] = [];
  const re = /<mark>([\s\S]*?)<\/mark>/g;
  let last = 0;
  for (let m = re.exec(snippet); m; m = re.exec(snippet)) {
    if (m.index > last) parts.push({ text: decode(snippet.slice(last, m.index)), mark: false });
    parts.push({ text: decode(m[1]), mark: true });
    last = re.lastIndex;
  }
  if (last < snippet.length) parts.push({ text: decode(snippet.slice(last)), mark: false });
  return parts;
}

function decode(s: string): string {
  return s.replace(/&(amp|lt|gt|quot|#39|#34);/g, (e) => ENTITIES[e] ?? e);
}
