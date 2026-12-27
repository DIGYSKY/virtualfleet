const plural = (n: number, one: string, many: string) => `${n} ${n > 1 ? many : one}`;

/** The previews of the pull requests of an app. */
export const previewsFr = {
  previews: {
    title: "Aperçus des pull requests",
    pitch:
      "Chaque pull request ouverte obtient une copie de l'application à sa propre adresse. L'aperçu suit ses commits et disparaît avec elle.",
    needsForge:
      "Il faut un accès à la forge, pour voir les pull requests, et le port de l'application. Les deux se règlent avec « Modifier ».",
    start: "Activer les aperçus",
    edit: "Régler",
    stop: "Arrêter",
    stopTitle: "Arrêter les aperçus ?",
    stopBody: (n: number) =>
      n
        ? `${plural(n, "aperçu disparaît", "aperçus disparaissent")} avec ${n > 1 ? "leurs" : "ses"} volumes. L'application ne change pas, et les réglages des aperçus restent.`
        : "L'application ne change pas, et les réglages des aperçus restent.",
    stopped: "Les aperçus sont arrêtés",
    stopFailed: "Les aperçus n'ont pas été arrêtés",

    dialog: (app: string) => `Aperçus de ${app}`,
    dialogHint: "Un aperçu ne reçoit ni les variables, ni les secrets, ni les données de l'application.",
    host: "Adresse des aperçus",
    hostHint: (example: string) => `Chaque aperçu aura la sienne, comme ${example}.`,
    noDomain: "Il faut un domaine géré par VirtualFleet",
    noDomainHint: "Il donne à chaque aperçu son adresse, et à tous un même certificat.",
    addDomain: "Ajouter un domaine",
    badHost: "Donnez un nom à eux sous un domaine géré, comme apercu.exemple.fr.",
    movesAll:
      "Avec une autre adresse, les aperçus en ligne disparaissent et sont refaits, sans leurs données.",
    most: "Aperçus en même temps",
    mostHint: "Les pull requests modifiées en dernier passent d'abord.",
    badMost: "Entre 1 et 20.",
    days: "Durée sans commit",
    daysUnit: "jours",
    daysHint: "Un aperçu plus ancien disparaît, jusqu'au prochain commit.",
    badDays: "Entre 1 et 90.",
    variables: "Variables des aperçus",
    variablesHint:
      "L'application se sert de celles-ci. Donnez des valeurs de test : un champ laissé vide donne une valeur vide.",
    noVariables: "L'application n'a pas de variable. Vous pouvez en ajouter pour les aperçus.",
    kept: "Valeur gardée. Saisissez-en une autre pour la remplacer.",
    add: "Ajouter une variable",
    variableName: "Nom",
    variableValue: "Valeur",
    badName: "Lettres, chiffres et tirets bas, sans commencer par un chiffre.",
    twice: "Cette variable est déjà là.",
    removeVariable: (name: string) => `Retirer ${name}`,
    save: "Enregistrer",
    saved: "Les réglages des aperçus sont enregistrés",
    savedHint: "Un aperçu en ligne les reçoit à son prochain déploiement.",
    started: "Les aperçus sont activés",
    startedHint: "Les pull requests ouvertes sont déployées dans la minute.",
    saveFailed: "Les réglages n'ont pas été enregistrés",

    pull: "Pull request",
    preview: "Aperçu",
    limits: (used: number, most: number, days: number) =>
      `${used} sur ${most}, ${plural(days, "jour", "jours")} sans commit au plus`,
    none: "Aucune pull request ouverte",
    noneHint: "VirtualFleet regarde le dépôt chaque minute.",
    notYet: "VirtualFleet n'a pas encore lu les pull requests.",
    failed: "Les pull requests n'ont pas pu être lues",
    failedHint: "Rien n'est supprimé en attendant.",
    missing: (names: string[]) =>
      names.length > 1
        ? `Les aperçus n'ont pas de valeur pour ${names.join(", ")}`
        : `Les aperçus n'ont pas de valeur pour ${names.join("")}`,
    missingHint:
      "L'application a cette variable. Sans valeur de test, les nouvelles versions des aperçus échouent.",
    give: "Donner une valeur",
    address: (host: string) => `L'adresse ${host}`,
    certificate: "Le certificat commun n'est pas prêt",
    from: (branch: string, author?: string) => (author ? `${branch}, par ${author}` : branch),
    until: (when: string) => `Jusqu'au ${when} sans nouveau commit`,
    reason: {
      soon: "En préparation",
      fork: "Pas d'aperçu : elle vient d'un autre dépôt, dont le code pourrait lancer n'importe quoi ici.",
      limit: "Pas de place : il y a déjà autant d'aperçus que permis.",
      idle: "Pas d'aperçu : aucun commit depuis longtemps.",
      left: "Aperçu supprimé, jusqu'au prochain commit.",
    },
    number: (n: number) => `(n°\u00a0${n})`,
    deploy: "Redéployer",
    deployOf: (n: number) => `Redéployer l'aperçu de la pull request ${n}`,
    make: "Créer",
    makeOf: (n: number) => `Créer l'aperçu de la pull request ${n}`,
    asked: (n: number) => `L'aperçu de la pull request ${n} se prépare`,
    deployFailed: (n: number) => `L'aperçu de la pull request ${n} n'a pas été déployé`,
    remove: "Supprimer",
    removeOf: (n: number) => `Supprimer l'aperçu de la pull request ${n}`,
    removeTitle: (n: number) => `Supprimer l'aperçu de la pull request ${n} ?`,
    removeBody:
      "Son conteneur et ses volumes disparaissent. Le prochain commit de la pull request le refait.",
    removed: (n: number) => `L'aperçu de la pull request ${n} est supprimé`,
    removeFailed: (n: number) => `L'aperçu de la pull request ${n} n'a pas été supprimé`,

    password: "Mot de passe des aperçus",
    passwordHint: (project: string) =>
      `Il ouvre tous les aperçus du projet ${project}, et rien d'autre. À donner aux personnes qui doivent les voir.`,
    show: "Afficher",
    hide: "Masquer",
    change: "Changer",
    changeTitle: "Changer le mot de passe des aperçus",
    changeHint: "Les personnes qui avaient ouvert un aperçu devront saisir le nouveau.",
    newPassword: "Nouveau mot de passe",
    newPasswordHint: "Au moins 8 caractères. Laissez vide pour que VirtualFleet en choisisse un.",
    shortPassword: "Au moins 8 caractères, ou rien.",
    passwordChanged: "Le mot de passe des aperçus a changé",
    passwordFailed: "Le mot de passe n'a pas pu être lu",
    passwordNotChanged: "Le mot de passe n'a pas changé",

    of: (n: number, app: string) => `Aperçu de la pull request ${n} de ${app}`,
    ofHint:
      "Il a les réglages de construction de son application et les variables des aperçus. Il disparaît avec la pull request.",
    follows: "À chaque commit de la pull request",
    seeApp: (app: string) => `Aller à ${app}`,
    seePull: "Voir la pull request",
    group: "Aperçus",
    groupStays: "Ce groupe est celui des aperçus d'un projet : il reste isolé et disparaît avec eux.",
    protected: "Mot de passe des aperçus demandé",
  },
};
