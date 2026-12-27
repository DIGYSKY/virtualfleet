import { expect, test } from "vitest";
import { randomValue } from "./secrets";

test("a generated value has only letters and digits", () => {
  expect(randomValue()).toMatch(/^[A-Za-z0-9]{32}$/);
  expect(randomValue()).not.toBe(randomValue());
});
