/** What VirtualFleet reads in a Dockerfile, and in the example of variables next to it. */
export const imageFr = {
  image: {
    from: (file: string) => `Trouvé dans ${file}.`,
    port: "Une version n'est mise en ligne que si ce port répond.",
    check:
      "Vérifiez les valeurs trouvées : un exemple sert souvent au développement. Celles qui restent vides ne sont pas envoyées.",
    secret: "À donner : la valeur de l'exemple n'est jamais reprise.",
    argument: (name: string) => `Argument ${name}`,
    argumentHint: (file: string) => `Demandé par ${file}, sans valeur par défaut.`,
    known: (list: readonly string[]) => `Avec une valeur par défaut dans le fichier : ${list.join(", ")}`,
    lastStage: (name: string) => (name ? `${name} (la dernière)` : "La dernière"),
    problem: (file: string) => `VirtualFleet ne comprend pas ${file}`,
    later: (names: readonly string[]) =>
      `Il attend ${names.length > 1 ? "des variables" : "une variable"}, à donner ensuite dans les réglages de son conteneur : ${names.join(", ")}.`,

    title: "Le dépôt demande de nouveaux réglages",
    hint: "Rien ne change sans votre accord.",
    see: "Choisir les réglages",
    ignoreAll: "Tout ignorer",
    ignore: "Ignorer",
    accept: "Appliquer et déployer",
    dialog: (name: string) => `Nouveaux réglages pour ${name}`,
    dialogHint:
      "Ce qui est coché est donné à l'application, puis la version est déployée de nouveau. Le reste est ignoré, et ne sera plus proposé.",
    asks: {
      port: (_: string, value: string, before: string) =>
        before ? `Port ${value} au lieu de ${before}` : `Port ${value}`,
      argument: (name: string) => `Argument de construction ${name}`,
      variable: (name: string) => `Variable ${name}`,
      volume: (name: string) => `Volume pour ${name}`,
    },
    portFollows: "Les points d'entrée de l'application suivent.",
    valueOf: (what: string) => `Valeur de ${what}`,
    volumeOf: (path: string) => `Nom du volume pour ${path}`,
    needed: "Donnez une valeur, ou décochez ce réglage.",
    accepted: "Les réglages sont appliqués",
    ignored: "Les réglages proposés sont ignorés",
    failed: "Les réglages n'ont pas changé",
    alert: (name: string) => `Le dépôt de ${name} demande de nouveaux réglages`,
    alertSince: (at: string) => `Depuis ${at.replace(/^à /, "")}. Rien ne change sans votre accord.`,
  },
};
