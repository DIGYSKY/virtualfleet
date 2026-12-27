import { expect, test } from "vitest";
import { type EnvLike, mergeEnv, parseEnv, rowsOf, writeEnv } from "./envText";
import cases from "./envText.cases.json";

// internal/envfile/envfile_test.go reads the same cases.
test.for(cases)("reads $what", ({ text, entries, problems = [] }) => {
  const read = parseEnv(text);
  expect(read.entries.map((e) => [e.name, e.value])).toEqual(entries);
  expect(read.problems.map((p) => [p.line, p.kind])).toEqual(problems);
});

test("writes a value that reads the same", () => {
  expect(writeEnv("A", "simple value")).toBe("A=simple value");
  expect(writeEnv("A", " # it")).toBe("A=' # it'");
  expect(writeEnv("A", '"My site" <me@example.org>')).toBe('A="My site" <me@example.org>');
  const parts = ["a", " ", "#", '"', "'", "\\", "$", "\n", "\r", "\t", "=", "\\n"];
  for (const a of parts)
    for (const b of parts)
      for (const c of parts) {
        const value = a + b + c;
        const line = writeEnv("NAME", value);
        expect(line).not.toContain("\n");
        expect(parseEnv(`${line}\nNEXT=1`)).toEqual({
          entries: [
            { name: "NAME", value, line: 1 },
            { name: "NEXT", value: "1", line: 2 },
          ],
          problems: [],
        });
      }
});

const source = `# The shop
export SITE="https://a.fr" # public
KEY="one
two"

not a variable
OLD=1
# the end
`;

test("goes from the text to the lines and back without a loss", () => {
  const make = ({ name, value }: { name: string; value: string }, id: number) => ({ id, name, value });
  const rows = rowsOf(parseEnv(source).entries, [], make);
  expect(rows.map((r) => r.name)).toEqual(["SITE", "KEY", "OLD"]);
  expect(mergeEnv(source, rows)).toBe(source);
  expect(mergeEnv(source, [...rows].reverse())).toBe(source);

  const [site, key] = rows as [EnvLike, EnvLike];
  expect(
    mergeEnv(source, [{ ...site, value: "it's # b" }, key, { id: 9, name: "NEW", value: "2" }]),
  ).toBe(`# The shop
export SITE="it's # b" # public
KEY="one
two"

not a variable
# the end
NEW=2`);
});

test("keeps what is known about a row, and the secrets that have no value here", () => {
  const rows: (EnvLike & { from?: string })[] = [
    { id: -1, name: "SITE", value: "a", from: ".env.example" },
    { id: 4, name: "GONE", value: "b" },
    { id: 5, name: "KEPT" },
    { id: 6, name: "GIVEN" },
    { id: 7, name: "", value: "c" },
    { id: 9, name: "SHARED", value: "", shared: "db-password" },
    { id: 10, name: "TYPED", value: "", shared: "db-password" },
  ];
  expect(mergeEnv("", rows)).toBe("SITE=a\nGONE=b");
  expect(
    rowsOf(parseEnv("SITE=z\nGIVEN=1\nSITE=y\nTYPED=2").entries, rows, ({ name, value }, id) => ({
      id,
      name,
      value,
    })),
  ).toEqual([
    { id: 5, name: "KEPT" },
    { id: 7, name: "", value: "c" },
    { id: 9, name: "SHARED", value: "", shared: "db-password" },
    { id: -1, name: "SITE", value: "z", from: ".env.example" },
    { id: 6, name: "GIVEN", value: "1" },
    { id: 11, name: "SITE", value: "y" },
    { id: 10, name: "TYPED", value: "2" },
  ]);
});
