/** The groups of the global search, in their usual order. */
export const kinds = [
  "instances",
  "apps",
  "projects",
  "previews",
  "groups",
  "entrypoints",
  "domains",
  "networks",
  "ports",
  "volumes",
  "pools",
  "images",
  "backups",
  "snapshots",
  "routines",
  "alerts",
  "settings",
  "secrets",
  "scripts",
  "access",
  "actions",
  "catalog",
  "pages",
] as const;
export type Kind = (typeof kinds)[number];

export type Searchable = {
  kind: Kind;
  label: string;
  /** Found too, but after the ones whose name matches. */
  words?: (string | undefined)[];
};

/** Without the accents nor the capitals: nobody types them in a search. */
export const plain = (text: string) => text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();

/** How well an entry answers: 0 is its very name, and nothing means not at all. */
function rank(entry: Searchable, wanted: string, words: string[]): number | undefined {
  const label = plain(entry.label);
  if (label === wanted) return 0;
  if (label.startsWith(wanted)) return 1;
  const others = plain((entry.words ?? []).filter(Boolean).join(" "));
  let worst = 0;
  for (const word of words) {
    const at = label.indexOf(word);
    if (at < 0 && !others.includes(word)) return undefined;
    const starts = label.split(/[^\p{L}\p{N}]+/u).some((part) => part.startsWith(word));
    worst = Math.max(worst, at < 0 ? 4 : starts ? 2 : 3);
  }
  return worst;
}

const shown = 6;

export type Found<T> = {
  kind: Kind;
  items: T[];
  /** How many more there are. */
  more: number;
};

/** What answers a search, by kind: the kind with the best answer comes first. `whole` is a kind to show in full. */
export function search<T extends Searchable>(entries: readonly T[], text: string, whole?: Kind): Found<T>[] {
  const wanted = plain(text.trim());
  const words = wanted.split(/\s+/).filter(Boolean);
  if (!words.length) return [];
  const found = entries.flatMap((entry) => {
    const score = rank(entry, wanted, words);
    return score === undefined ? [] : [{ entry, score }];
  });
  return kinds
    .map((kind) => {
      const best = found.filter((f) => f.entry.kind === kind).sort((a, b) => a.score - b.score);
      // One line that offers a single answer would take its place.
      const all = kind === whole || best.length <= shown + 1;
      return {
        kind,
        score: best[0]?.score ?? Number.POSITIVE_INFINITY,
        items: best.slice(0, all ? undefined : shown).map((f) => f.entry),
        more: all ? 0 : best.length - shown,
      };
    })
    .filter((group) => group.items.length)
    .sort((a, b) => a.score - b.score)
    .map(({ kind, items, more }) => ({ kind, items, more }));
}
