import { expect, test } from "vitest";
import { strokeOf, translate } from "./usKeyboard";

const press = (
  key: string,
  code: string,
  held: Partial<Record<"shift" | "ctrl" | "alt" | "altGr", true>> = {},
) => ({
  key,
  code,
  shiftKey: !!held.shift,
  ctrlKey: !!held.ctrl,
  altKey: !!held.alt,
  getModifierState: (name: string) => name === "AltGraph" && !!held.altGr,
});

test("types on an American keyboard what a French one gives", () => {
  expect(translate(press("a", "KeyQ"), false)).toEqual(["KeyA"]);
  expect(translate(press("1", "Digit1", { shift: true }), false)).toEqual(["Digit1"]);
  expect(translate(press("&", "Digit1"), false)).toEqual(["ShiftLeft", "Digit7"]);
  expect(translate(press("A", "KeyQ", { shift: true }), false)).toEqual(["ShiftLeft", "KeyA"]);
  // AltGr on Windows, then Option on a Mac.
  expect(translate(press("{", "Digit4", { ctrl: true, alt: true, altGr: true }), false)).toEqual([
    "ShiftLeft",
    "BracketLeft",
  ]);
  expect(translate(press("{", "Digit5", { alt: true }), true)).toEqual(["ShiftLeft", "BracketLeft"]);
});

test("keeps the shortcuts and the other keys", () => {
  expect(translate(press("c", "KeyC", { ctrl: true }), false)).toEqual(["ControlLeft", "KeyC"]);
  expect(translate(press("f", "KeyF", { alt: true }), false)).toEqual(["AltLeft", "KeyF"]);
  expect(translate(press("F2", "F2", { ctrl: true, alt: true }), true)).toEqual([
    "ControlLeft",
    "AltLeft",
    "F2",
  ]);
  expect(translate(press("Tab", "Tab", { shift: true }), false)).toEqual(["ShiftLeft", "Tab"]);
  expect(translate(press("Enter", ""), false)).toEqual(["Enter"]);
  expect(translate(press("Shift", "ShiftLeft", { shift: true }), false)).toBeUndefined();
});

test("knows what an American keyboard cannot type", () => {
  expect(translate(press("é", "Digit2"), false)).toBeNull();
  expect(translate(press("Dead", "BracketLeft"), false)).toBeNull();
  const ascii = Array.from({ length: 95 }, (_, n) => String.fromCharCode(32 + n));
  expect(ascii.filter((c) => !strokeOf(c))).toEqual([]);
  expect(new Set(ascii.map((c) => strokeOf(c)?.join())).size).toBe(95);
});
