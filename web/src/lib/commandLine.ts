/** Cuts a command into words. Quotes keep spaces together. */
export function splitWords(text: string) {
  const words: string[] = [];
  for (const [, word = ""] of text.matchAll(/((?:"[^"]*"|'[^']*'|[^\s"'])+)/g)) {
    words.push(word.replace(/"([^"]*)"|'([^']*)'/g, (_, double, single) => double ?? single));
  }
  return words;
}

/** Quotes a word for the shell, only when it needs it. No backslash: `splitWords` and the CLI know none. */
export const quote = (word: string) =>
  /^[\w@%+=:,./-]+$/.test(word) ? word : `'${word.replaceAll("'", `'"'"'`)}'`;
