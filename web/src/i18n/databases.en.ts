import type { databasesFr } from "./databases.fr";

export const databasesEn: typeof databasesFr = {
  databases: {
    alert: (name, used, limit) => `The database ${name} has ${used} of its ${limit} connections`,
    crowded: (name, would, limit) =>
      `The database ${name} would have about ${would} connections, and it accepts ${limit}`,
    pool: "Beyond that, it refuses the next ones. In its settings, turn on “Share the connections (PgBouncer)”, then deploy it again, and then the apps that use it.",
    pooled:
      "Beyond that, it refuses the next ones. PgBouncer is on already: deploy again the apps that still connect to it directly.",
    setting: "Connections of a database above",
    settingHint: "For each PostgreSQL of the catalog.",
  },
};
