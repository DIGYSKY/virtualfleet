import type { KeyboardEvent as ReactKeyboardEvent } from "react";

/** What the page can ask of a terminal or of a screen. */
export type ConsoleHandle = {
  focus: () => void;
  /** Types a text. Gives the characters that could not be typed. */
  type: (text: string, signal: AbortSignal) => Promise<string>;
  ctrlAltDel?: () => void;
};

/** Ctrl + Alt + Shift, in any order: a console keeps every other key for itself. */
export const releases = (e: KeyboardEvent | ReactKeyboardEvent) =>
  e.type === "keydown" &&
  e.ctrlKey &&
  e.altKey &&
  e.shiftKey &&
  ["Control", "Alt", "Shift", "AltGraph", "Meta"].includes(e.key);
