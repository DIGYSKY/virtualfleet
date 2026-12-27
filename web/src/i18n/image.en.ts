import type { imageFr } from "./image.fr";

export const imageEn: typeof imageFr = {
  image: {
    from: (file) => `Found in ${file}.`,
    port: "A version only goes online if this port answers.",
    check:
      "Check the values that were found: an example is often made for development. The empty ones are not sent.",
    secret: "To give: the value of the example is never used.",
    argument: (name) => `Argument ${name}`,
    argumentHint: (file) => `${file} asks for it, and gives no default.`,
    known: (list) => `With a default in the file: ${list.join(", ")}`,
    lastStage: (name) => (name ? `${name} (the last one)` : "The last one"),
    problem: (file) => `VirtualFleet does not understand ${file}`,
    later: (names) =>
      `It expects ${names.length > 1 ? "variables" : "a variable"}, to give afterwards in the settings of its container: ${names.join(", ")}.`,

    title: "The repository asks for new settings",
    hint: "Nothing changes unless you agree.",
    see: "Choose the settings",
    ignoreAll: "Ignore all",
    ignore: "Ignore",
    accept: "Apply and deploy",
    dialog: (name) => `New settings for ${name}`,
    dialogHint:
      "The app gets what is checked, then the version is deployed again. The rest is ignored, and will not be suggested again.",
    asks: {
      port: (_, value, before) => (before ? `Port ${value} instead of ${before}` : `Port ${value}`),
      argument: (name) => `Build argument ${name}`,
      variable: (name) => `Variable ${name}`,
      volume: (name) => `Volume for ${name}`,
    },
    portFollows: "The entrypoints of the app follow.",
    valueOf: (what) => `Value of ${what}`,
    volumeOf: (path) => `Name of the volume for ${path}`,
    needed: "Give a value, or uncheck this setting.",
    accepted: "The settings are applied",
    ignored: "The suggested settings are ignored",
    failed: "The settings did not change",
    alert: (name) => `The repository of ${name} asks for new settings`,
    alertSince: (at) => `Since ${at}. Nothing changes unless you agree.`,
  },
};
