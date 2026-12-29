import type { updatesFr } from "./updates.fr";

/** The version of VirtualFleet and its updates: the English catalog. */
export const updatesEn: typeof updatesFr = {
  updates: {
    title: "Update",
    waiting: "update available",
    menu: "Settings, update available",
    installed: "Installed version",
    byHand: (version) => `${version}, installed by hand`,
    latest: "Last published version",
    unknown: "Not known yet",
    checked: "Last check",
    never: "Never",
    check: "Check now",
    checkFailed: "The check could not be done",
    available: (version) => `Version ${version} is available`,
    news: "See what is new",
    howTo: "On the server:",
    during: "Your instances keep running. The visitors of your entrypoints wait for a few seconds.",
    current: "VirtualFleet is up to date",
    manual: "This version cannot be compared",
    manualHint:
      "It was installed by hand, without a version number. The command below installs the last published version, then lets apt follow the next ones.",
    manualRisk:
      "If your version is more recent than the last published one, wait for the next: the database might no longer open.",
    offline: "Cannot look for an update",
    offlineHint: "The server could not read the list of versions. It needs access to apt.virtualfleet.fr.",
    automatic: "Look for an update every day",
    automaticHint:
      "The server reads the public list of versions on apt.virtualfleet.fr, hosted by GitHub. It sends nothing about your installation. Nothing installs by itself.",
    saved: "The setting is saved",
    about: "About",
    license: "License",
    licenseName: "GNU AGPL v3, free software",
    links: "Links",
    site: "Website",
    docs: "Documentation",
    notes: "Release notes",
    source: "Source code",
  },
};
