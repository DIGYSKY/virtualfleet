import type { Messages } from "@/i18n/i18n";

/**
 * Variables as text, such as a .env file. internal/envfile reads the same grammar: it takes
 * each line for itself, and nothing is replaced in a value.
 */
export type EnvEntry = { name: string; value: string /** From 1. */; line: number };
export type EnvProblem = { line: number; kind: "name" | "quote"; text: string };

/** What was typed as text, with its comments. It stays when the lines show again. */
export type EnvText = { source: string; shown: boolean };

/**
 * `value` is undefined for a secret that exists: it never comes out of the server. `shared` is
 * the secret of the group that gives the value, in a `file` when it has a path.
 */
export type EnvLike = { id: number; name: string; value?: string; shared?: string; file?: string };

/** What a text does not show, and leaves as it is. */
export const isHidden = (r: EnvLike) => r.value === undefined || r.shared !== undefined;

/** An entry, or lines that are not one, as they were typed. */
type Piece = { raw: string; entry?: EnvEntry; start?: string; end?: string };

const escapes: Record<string, string> = { "\\": "\\", '"': '"', $: "$", n: "\n", r: "\r", t: "\t" };

function closing(text: string, quote: string) {
  for (let i = 0; i < text.length; i++) {
    if (text[i] === quote) return i;
    if (text[i] === "\\" && quote === '"') i++;
  }
  return -1;
}

/** A value between quotes, which may end on another line. */
function quoted(lines: string[], first: number, start: string) {
  const quote = start[0];
  if (quote !== '"' && quote !== "'") return undefined;
  const read: string[] = [];
  let rest = start.slice(1);
  for (let last = first; ; ) {
    const at = closing(rest, quote);
    if (at >= 0) {
      const after = rest.slice(at + 1);
      // Such as "My site" <me@example.org>, or the quote of another value.
      if (!/^\s*(#.*)?$/.test(after)) return last === first ? undefined : "open";
      const text = [...read, rest.slice(0, at)].join("\n");
      const value = quote === '"' ? text.replace(/\\([\\"$nrt])/g, (_, c: string) => escapes[c] ?? c) : text;
      return { value, last, after };
    }
    read.push(rest);
    if (++last === lines.length) return "open";
    rest = lines[last] ?? "";
  }
}

function read(text: string) {
  const pieces: Piece[] = [];
  const problems: EnvProblem[] = [];
  const all = text.replace(/^\ufeff/, "").split("\n");
  const lines = all.map((l) => l.replace(/\r$/, ""));
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i] ?? "";
    const found = /^(\s*(?:export\s+)?)([^\s=#]+)\s*=(.*)$/.exec(line);
    if (!found) {
      pieces.push({ raw: line });
      if (/^\s*[^\s#]/.test(line)) problems.push({ line: i + 1, kind: "name", text: line.trim() });
      continue;
    }
    const [, start = "", name = "", rest = ""] = found;
    const inside = quoted(lines, i, rest.trim());
    if (typeof inside === "object") {
      const entry = { name, value: inside.value, line: i + 1 };
      pieces.push({
        raw: lines.slice(i, inside.last + 1).join("\n"),
        entry,
        start,
        end: inside.after.trimEnd(),
      });
      i = inside.last;
      continue;
    }
    if (inside === "open") problems.push({ line: i + 1, kind: "quote", text: name });
    const end = /\s#.*$/.exec(rest)?.[0] ?? "";
    pieces.push({
      raw: line,
      entry: { name, value: rest.slice(0, rest.length - end.length).trim(), line: i + 1 },
      start,
      end: end.trimEnd(),
    });
  }
  return { pieces, problems };
}

/** The variables of a text, and its lines that are not right. */
export function parseEnv(text: string): { entries: EnvEntry[]; problems: EnvProblem[] } {
  const { pieces, problems } = read(text);
  return { entries: pieces.flatMap((p) => p.entry ?? []), problems };
}

/** A line of the text, with quotes when they are needed. */
export function writeEnv(name: string, value: string) {
  const double = value
    .replace(/[\\"$]/g, "\\$&")
    .replace(/\n/g, "\\n")
    .replace(/\r/g, "\\r")
    .replace(/\t/g, "\\t");
  const ways = [value, `'${value}'`, `"${double}"`].map((text) => `${name}=${text}`);
  const isRight = (line: string) => {
    const { entries, problems } = parseEnv(line);
    return !line.includes("\n") && !problems.length && entries.length === 1 && entries[0]?.value === value;
  };
  return ways.find(isRight) ?? `${name}="${double}"`;
}

/** The ones that the text shows. A line without a name cannot be there. */
const shownRows = (rows: readonly EnvLike[]) =>
  rows.flatMap((r) => (r.name && !isHidden(r) ? [{ name: r.name, value: r.value ?? "" }] : []));

/** The text for these rows. What did not change stays as it was typed, with the comments. */
export function mergeEnv(source: string, rows: readonly EnvLike[]) {
  const left = shownRows(rows);
  const { pieces } = read(source);
  const key = (all: { name: string; value: string }[]) =>
    JSON.stringify(all.map((r) => JSON.stringify([r.name, r.value])).sort());
  if (key(left) === key(pieces.flatMap((p) => p.entry ?? []))) return source;
  const out = pieces.flatMap(({ raw, entry, start = "", end = "" }) => {
    if (!entry) return [raw];
    let at = left.findIndex((r) => r.name === entry.name && r.value === entry.value);
    if (at >= 0) {
      left.splice(at, 1);
      return [raw];
    }
    at = left.findIndex((r) => r.name === entry.name);
    const [row] = at < 0 ? [] : left.splice(at, 1);
    return row ? [`${start}${writeEnv(row.name, row.value)}${end && ` ${end.trim()}`}`] : [];
  });
  if (left.length && out.at(-1) === "") out.pop();
  return [...out, ...left.map((r) => writeEnv(r.name, r.value))].join("\n");
}

/** The rows for a text. The ones that it names again keep what else is known about them. */
export function rowsOf<R extends EnvLike>(
  entries: readonly EnvEntry[],
  rows: readonly R[],
  make: (entry: EnvEntry, id: number) => R,
  /** The last number that is taken elsewhere. */
  taken = 0,
  /** The secrets that the server has: without a line, they stay as they are there. */
  kept: ReadonlySet<string> = new Set(),
): R[] {
  const left = [...rows];
  let id = Math.max(taken, ...rows.map((r) => r.id));
  const next = entries.map((entry) => {
    const at = left.findIndex((r) => r.name === entry.name && r.file === undefined);
    const [row] = at < 0 ? [] : left.splice(at, 1);
    return row ? { ...row, value: entry.value, shared: undefined } : make(entry, ++id);
  });
  const names = new Set(entries.map((e) => e.name));
  return [
    ...left.flatMap((r) => {
      if (isHidden(r) || !r.name) return [r];
      return kept.has(r.name) && !names.has(r.name) ? [{ ...r, value: undefined }] : [];
    }),
    ...next,
  ];
}

export const sayProblem = ({ line, kind, text }: EnvProblem, t: Messages) =>
  kind === "quote"
    ? t.env.openQuote(line, text)
    : t.env.noName(line, text.length > 30 ? `${text.slice(0, 30)}…` : text);

/** Lines that are not variables would be lost without a word: they stop the window, in both views. */
export function envMistake(text: EnvText | undefined, t: Messages) {
  const { problems } = parseEnv(text?.source ?? "");
  return problems.map((p) => sayProblem(p, t)).join(" ") || undefined;
}
