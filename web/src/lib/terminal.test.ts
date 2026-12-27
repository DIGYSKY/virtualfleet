import { expect, test } from "vitest";
import { plainText } from "./terminal";

const esc = String.fromCharCode(27);
const bell = String.fromCharCode(7);

test.each([
  ["plain\ttext", "plain\ttext"],
  [`${esc}[1;31merror${esc}[0m: no`, "error: no"],
  [`${esc}]0;a title${bell}after`, "after"],
  [`${esc}]8;;https://a.b${esc}\\link${esc}]8;;${esc}\\`, "link"],
  ["10 %\r50 %\r100 %\r", "100 %"],
  [`${esc}(Bx${bell}y`, "xy"],
  ["été 日本 🚢", "été 日本 🚢"],
  [`cut ${esc}[`, "cut "],
])("shows %j as %j", (line, shown) => expect(plainText(line)).toBe(shown));
