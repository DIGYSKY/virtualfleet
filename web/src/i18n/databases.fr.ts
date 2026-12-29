/** The connections of the PostgreSQL of the catalog. */
export const databasesFr = {
  databases: {
    alert: (name: string, used: number, limit: number) => `La base ${name} a ${used} connexions sur ${limit}`,
    crowded: (name: string, would: number, limit: number) =>
      `La base ${name} aurait environ ${would} connexions, et elle en accepte ${limit}`,
    pool: "Au-delà, elle refuse les suivantes. Dans ses réglages, activez « Partager les connexions (PgBouncer) », puis redéployez-la, et ensuite les applications qui l'utilisent.",
    pooled:
      "Au-delà, elle refuse les suivantes. PgBouncer est déjà activé : redéployez les applications qui s'y connectent encore directement.",
    setting: "Connexions d'une base à plus de",
    settingHint: "Pour chaque PostgreSQL du catalogue.",
  },
};
