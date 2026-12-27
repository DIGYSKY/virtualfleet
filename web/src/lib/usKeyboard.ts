/** Keys to press together, by their place on the keyboard. The last one comes last. */
export type Stroke = readonly string[];

// Place of the key, what it types, what it types with Shift.
const rows: [string, string, string][] = [
  ["Backquote", "`", "~"],
  ...[..."1234567890"].map((n, i): [string, string, string] => [`Digit${n}`, n, "!@#$%^&*()".charAt(i)]),
  ["Minus", "-", "_"],
  ["Equal", "=", "+"],
  ["BracketLeft", "[", "{"],
  ["BracketRight", "]", "}"],
  ["Backslash", "\\", "|"],
  ["Semicolon", ";", ":"],
  ["Quote", "'", '"'],
  ["Comma", ",", "<"],
  ["Period", ".", ">"],
  ["Slash", "/", "?"],
  ...[..."abcdefghijklmnopqrstuvwxyz"].map((c): [string, string, string] => [
    `Key${c.toUpperCase()}`,
    c,
    c.toUpperCase(),
  ]),
];

const strokes = new Map<string, Stroke>([
  [" ", ["Space"]],
  ["\n", ["Enter"]],
  ["\t", ["Tab"]],
  ...rows.flatMap(([code, plain, shifted]): [string, Stroke][] => [
    [plain, [code]],
    [shifted, ["ShiftLeft", code]],
  ]),
]);

/** What to press on an American keyboard to type a character, if it can be. */
export const strokeOf = (character: string) => strokes.get(character);

const alone = new Set([
  "Shift",
  "Control",
  "Alt",
  "AltGraph",
  "Meta",
  "CapsLock",
  "NumLock",
  "Fn",
  "Process",
  "Unidentified",
]);

type Key = Pick<KeyboardEvent, "key" | "code" | "shiftKey" | "ctrlKey" | "altKey" | "getModifierState">;

/**
 * What to press on an American keyboard to get what a key gives on this one.
 * `undefined` for a key that does nothing alone, `null` for a character that an
 * American keyboard does not have.
 */
export function translate(e: Key, mac: boolean): Stroke | null | undefined {
  if (alone.has(e.key)) return undefined;
  if (e.key === "Dead") return null;
  const typed = [...e.key].length === 1;
  // Windows says Ctrl and Alt for AltGr. On a Mac, Option writes the other characters.
  const altGr = e.getModifierState("AltGraph");
  const held = [
    ...(e.ctrlKey && !altGr ? ["ControlLeft"] : []),
    ...(e.altKey && !altGr && !(mac && typed) ? ["AltLeft"] : []),
  ];
  if (!typed) return [...held, ...(e.shiftKey ? ["ShiftLeft"] : []), e.code || e.key];
  const stroke = strokeOf(e.key);
  return stroke ? [...held, ...stroke] : null;
}

export const isMac = () => /mac|iphone|ipad/i.test(navigator.userAgent);
