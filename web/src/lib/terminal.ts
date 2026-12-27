// Written with codes, since these characters cannot be seen in a source file.
const esc = "\\u001b";
const sequences = new RegExp(
  // Titles and links, up to their end; then colours and moves; then the short ones.
  `${esc}\\][^\\u0007${esc}]*(?:\\u0007|${esc}\\\\)?|${esc}\\[[0-?]*[ -/]*[@-~]|${esc}[ -/]*[0-~]`,
  "g",
);
const controls = /[^\P{Cc}\t]/gu;

/** What a terminal would show for one line, without its colours. */
export function plainText(line: string) {
  const text = line.replace(sequences, "").replace(/\r+$/, "");
  // A progress bar writes over its own line: only the last state counts.
  return text.slice(text.lastIndexOf("\r") + 1).replace(controls, "");
}
