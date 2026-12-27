/**
 * Page-scoped variables, set by a scrubbable number in prose.
 *
 * The Tangle / Idyll idea: a sentence with a number the reader can drag, and
 * everything downstream — another sentence, a chart, a fence — follows. Same
 * shape as `widgets/playbackClock.ts`: a tiny external store rather than a
 * context, so a number in a paragraph and a widget three sections down can
 * share a value without a common React ancestor.
 */

type Listener = () => void;

interface PageVarsScope {
  values: Map<string, number | string | boolean>;
  listeners: Set<Listener>;
  /** Cached so `useSyncExternalStore` sees a stable snapshot between changes. */
  snapshot: Readonly<Record<string, number | string | boolean>>;
}

const DEFAULT_SCOPE = "";
const EMPTY_SNAPSHOT: Readonly<Record<string, number | string | boolean>> = Object.freeze({});
const scopes = new Map<string, PageVarsScope>();

function scopeOf(scope: string): PageVarsScope {
  let s = scopes.get(scope);
  if (!s) {
    s = { values: new Map(), listeners: new Set(), snapshot: EMPTY_SNAPSHOT };
    scopes.set(scope, s);
  }
  return s;
}

function refresh(s: PageVarsScope) {
  s.snapshot = s.values.size === 0 ? EMPTY_SNAPSHOT : Object.fromEntries(s.values);
  for (const fn of s.listeners) fn();
}

export function subscribePageVars(fn: Listener, scope = DEFAULT_SCOPE): () => void {
  const s = scopeOf(scope);
  s.listeners.add(fn);
  return () => {
    s.listeners.delete(fn);
    if (scope !== DEFAULT_SCOPE && s.listeners.size === 0 && s.values.size === 0) {
      scopes.delete(scope);
    }
  };
}

export function pageVars(scope = DEFAULT_SCOPE): Readonly<Record<string, number | string | boolean>> {
  return scopes.get(scope)?.snapshot ?? EMPTY_SNAPSHOT;
}

export function getPageVar(name: string, scope = DEFAULT_SCOPE): number | string | boolean | undefined {
  return scopes.get(scope)?.values.get(name);
}

export function setPageVar(name: string, value: number | string | boolean, scope = DEFAULT_SCOPE) {
  const s = scopeOf(scope);
  if (s.values.get(name) === value) return;
  s.values.set(name, value);
  refresh(s);
}

/**
 * Declare a default without overwriting what the reader has already set.
 * A control re-rendering must not snap its own value back.
 */
export function initPageVar(name: string, value: number | string | boolean, scope = DEFAULT_SCOPE) {
  const s = scopeOf(scope);
  if (s.values.has(name)) return;
  s.values.set(name, value);
  refresh(s);
}

/** Only the numeric variables, which is what an expression can use. */
export function numericPageVars(scope = DEFAULT_SCOPE): Record<string, number> {
  const out: Record<string, number> = {};
  const s = scopes.get(scope);
  if (!s) return out;
  for (const [key, value] of s.values) {
    if (typeof value === "number") out[key] = value;
    else if (typeof value === "boolean") out[key] = value ? 1 : 0;
  }
  return out;
}

/** Test seam, and what a page navigation calls. */
export function resetPageVars(scope?: string) {
  const key = typeof scope === "string" ? scope : DEFAULT_SCOPE;
  const s = scopes.get(key);
  if (!s) return;
  s.values.clear();
  refresh(s);
  if (key !== DEFAULT_SCOPE && s.listeners.size === 0) scopes.delete(key);
}

/**
 * A `<select>` hands back strings; an option that reads as a number is stored
 * as one, so expressions (`numericPageVars`) can use it. Only a canonical
 * spelling converts (`"4"`, not `"04"`), so the select still finds its option.
 */
export function coercePageVarValue(raw: string): number | string {
  const n = Number(raw);
  return raw !== "" && Number.isFinite(n) && String(n) === raw ? n : raw;
}

// ── Substitution into fence bodies ──────────────────────────────────────────

/** `${name}` or bare `$name`; a lone `}` after a bare name is not part of it. */
const PLACEHOLDER = /\$(?:\{([A-Za-z_]\w*)\}|([A-Za-z_]\w*))/g;

/**
 * Replace `$name` in a fence body with the current value.
 *
 * Done on the YAML text rather than on the parsed tree so a placeholder can
 * stand where a number does — `values: [1, $n, 3]` — which is where authors
 * will reach for it. A name with no value is left alone, so the YAML still
 * parses and the error names the right thing.
 */
export function substitutePageVars(
  source: string,
  vars: Readonly<Record<string, number | string | boolean>> = pageVars(),
): string {
  if (!source.includes("$")) return source;
  return source.replace(PLACEHOLDER, (match, braced: string | undefined, bare: string | undefined) => {
    const name = (braced ?? bare)!;
    const value = Object.prototype.hasOwnProperty.call(vars, name) ? vars[name] : undefined;
    if (value === undefined) return match;
    return typeof value === "string" ? JSON.stringify(value) : String(value);
  });
}

/** Names a fence body refers to, so a caller can tell whether to re-parse. */
export function referencedVars(source: string): string[] {
  const out = new Set<string>();
  for (const match of source.matchAll(PLACEHOLDER)) out.add((match[1] ?? match[2])!);
  return [...out];
}
