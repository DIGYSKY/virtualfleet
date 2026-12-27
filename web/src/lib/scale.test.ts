import { expect, test } from "vitest";
import { niceTop } from "./scale";

test("rounds the top of a scale", () => {
  expect([0, 0.03, 1, 7, 36, 501, 1001].map((v) => niceTop(v))).toEqual([1, 0.05, 1, 10, 50, 1000, 2000]);
  const MiB = 1024 ** 2;
  expect([300 * MiB, 600 * MiB, 1024 * MiB].map((v) => niceTop(v, 1024) / MiB)).toEqual([500, 1024, 1024]);
});
