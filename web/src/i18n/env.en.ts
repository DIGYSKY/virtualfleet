import type { envFr } from "./env.fr";

export const envEn: typeof envFr = {
  env: {
    mode: (what) => `${what}: how to type them`,
    rows: "Lines",
    text: "Text",
    hint: "As in a .env file: one NAME=value line for each variable. The values show on the screen.",
    noName: (line, text) => `Line ${line}, “${text}”: write NAME=value.`,
    openQuote: (line, name) => `Line ${line}, ${name}: the quote is never closed.`,
    wrong: (line, name, why) => `Line ${line}, ${name}: ${why}`,
    fix: (count) => `${count > 1 ? "Lines" : "A line"} to fix in the text`,
    given: (name, why) => `${name}: ${why}`,
    kept: (names) => `Secrets kept as they are: ${names.join(", ")}.`,
    secret: (names) => `Kept secret, from their name or their value: ${names.join(", ")}.`,
    noExample: (file) =>
      `No example of the variables, such as .env.example, next to ${file}. If it expects some, add them here.`,
    emptyExample: (file) => `${file} holds no variable.`,
  },
};
