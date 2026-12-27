/** The variables of a container or of a build, as lines or as text. */
export const envFr = {
  env: {
    mode: (what: string) => `${what} : façon de saisir`,
    rows: "Lignes",
    text: "Texte",
    hint: "Comme dans un fichier .env : une ligne NOM=valeur par variable. Les valeurs se lisent à l'écran.",
    noName: (line: number, text: string) => `Ligne ${line}, « ${text} » : écrivez NOM=valeur.`,
    openQuote: (line: number, name: string) => `Ligne ${line}, ${name} : le guillemet n'est jamais fermé.`,
    wrong: (line: number, name: string, why: string) => `Ligne ${line}, ${name} : ${why}`,
    fix: (count: number) => `${count > 1 ? "Lignes" : "Ligne"} à corriger dans le texte`,
    given: (name: string, why: string) => `${name} : ${why}`,
    kept: (names: readonly string[]) => `Secrets gardés tels quels : ${names.join(", ")}.`,
    secret: (names: readonly string[]) =>
      `Gardées secrètes, d'après leur nom ou leur valeur : ${names.join(", ")}.`,
    noExample: (file: string) =>
      `Aucun fichier d'exemple des variables, comme .env.example, à côté de ${file}. S'il en attend, ajoutez-les ici.`,
    emptyExample: (file: string) => `${file} ne contient aucune variable.`,
  },
};
