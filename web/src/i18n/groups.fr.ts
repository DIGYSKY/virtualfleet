const plural = (n: number, one: string, many: string) => `${n} ${n > 1 ? many : one}`;

/** Groups of instances: their rules, their quotas and what is asked of all their instances. */
export const groupsFr = {
  groups: {
    title: "Groupes",
    search: "Rechercher un groupe",
    noMatch: "Aucun groupe ne correspond",
    see: "Voir les instances",
    open: "Voir le groupe",
    count: (n: number, running: number) =>
      n ? `${plural(n, "instance", "instances")}, ${running} en marche` : "Aucune instance",
    ofProject: "Projet",
    isolated: "Isolé",
    offline: "Sans Internet",
    menu: "Actions",
    menuOf: (name: string) => `Actions du groupe ${name}`,

    cpu: "Processeurs",
    cpuOf: (n: string) => `${n} vCPU`,
    memory: "Mémoire",
    disk: "Disques des VM",
    instances: "Instances",
    asked: "Demandé par ses instances, arrêtées comprises",
    of: (used: string, most: string) => `${used} sur ${most}`,
    unlimited: (names: string[]) =>
      `${names.join(", ")} : sans limite de processeur ou de mémoire, donc non compté${names.length > 1 ? "s" : ""}.`,
    network: "Réseau",
    networkOf: { ctr: "Réseau des conteneurs", vm: "Réseau des VM" },
    everybody: "Celui de tout le monde",
    own: "Le sien, fermé aux autres groupes",
    pool: "Pool des VM",
    usualPool: "Celui par défaut",
    outside: (names: string[]) =>
      names.length > 1
        ? `${names.join(", ")} ne sont pas sur le réseau du groupe.`
        : `${names.join(", ")} n'est pas sur le réseau du groupe.`,

    create: "Créer un groupe",
    submit: "Créer le groupe",
    created: (name: string) => `Le groupe ${name} est créé`,
    createFailed: "Le groupe n'a pas été créé",
    change: "Régler",
    changeTitle: (name: string) => `Régler le groupe ${name}`,
    save: "Enregistrer",
    saveAndStop: "Enregistrer et redémarrer",
    saved: (name: string) => `Le groupe ${name} est enregistré`,
    saveFailed: "Le groupe n'a pas été enregistré",
    name: "Nom",
    taken: (name: string) => `Un groupe s'appelle déjà ${name}.`,
    description: "Description",
    isolate: "Isoler ce groupe",
    isolateHint:
      "Ses instances ont un réseau à elles : elles se parlent, et aucun autre groupe ne les joint. Un point d'entrée ou un port publié reste possible.",
    defaultStays: "Le groupe default ne s'isole pas : son réseau est celui de tout le monde.",
    internet: "Accès à Internet",
    internetHint: "Sans lui, aucun port ne peut y être publié.",
    rules: "Pour les prochaines instances",
    rulesHint: "Ce qu'elles reçoivent quand rien n'est choisi. Celles qui existent ne changent pas.",
    quotas: "Quotas",
    quotasHint: "Ce que ses instances peuvent demander en tout, même arrêtées. Vide, aucune limite.",
    quotaLimits: "Chaque conteneur devra avoir une limite de processeur et de mémoire.",
    sizeHint: "Par exemple 8 Go.",
    badCpu: "Indiquez un nombre, comme 4 ou 2,5.",
    badSize: "Indiquez une taille, comme 8 Go.",
    badCount: "Indiquez un nombre entier.",
    moves: (n: number): string =>
      n > 1 ? "Ces instances s'arrêtent un moment" : "Cette instance s'arrête un moment",
    movesHint: "Elles changent de réseau, et d'adresse :",

    empty: "Ce groupe est vide.",
    allRun: "Toutes ses instances sont en marche.",
    noneRuns: "Aucune de ses instances n'est en marche.",
    started: (name: string) => `Le groupe ${name} démarre`,
    confirm: {
      stop: (name: string) => `Arrêter le groupe ${name} ?`,
      restart: (name: string) => `Redémarrer le groupe ${name} ?`,
    },
    how: {
      stop: "Dans l'ordre inverse du démarrage :",
      restart: "Une par une, dans l'ordre du démarrage :",
    },
    more: "Un moteur ne répond pas : d'autres instances peuvent s'arrêter aussi.",
    failed: {
      start: (name: string) => `Le groupe ${name} n'a pas démarré`,
      stop: (name: string) => `Le groupe ${name} ne s'est pas arrêté`,
      restart: (name: string) => `Le groupe ${name} n'a pas redémarré`,
    },

    copy: "Copier",
    copyTitle: (name: string) => `Copier le groupe ${name}`,
    copySubmit: "Copier le groupe",
    copied: (name: string) => `Le groupe ${name} est créé, ses copies arrivent`,
    copyFailed: "Le groupe n'a pas été copié",
    copyName: "Nom du nouveau groupe",
    copyHint: "Il aura les mêmes règles et les mêmes quotas.",
    copies: "Copies",
    copiesTo: (from: string, to: string) => `${from} devient ${to}`,
    copyRest:
      "Les points d'entrée et les réplicas ne sont pas copiés. Les copies démarrent dès qu'elles sont prêtes.",
    copyNames:
      "Sur le réseau du groupe, chaque copie répond aussi à l'ancien nom : les programmes se retrouvent sans rien changer.",
    copyShared:
      "Ce groupe n'est pas isolé : un programme qui en cherche un autre par son nom trouve encore l'original.",
    stopFirst: "Arrêtez d'abord ce groupe",
    stopFirstHint: "Ce que ses instances écrivent pendant la copie serait abîmé.",
    notProject: "Le groupe d'un projet ne se copie pas : créez un autre projet.",

    remove: "Supprimer",
    removeTitle: (name: string) => `Supprimer le groupe ${name} ?`,
    removeBody: "Il est vide : seules ses règles et son réseau disparaissent.",
    removed: (name: string) => `Le groupe ${name} est supprimé`,
    removeFailed: (name: string) => `Le groupe ${name} n'a pas été supprimé`,
    keepDefault: "Le groupe default existe toujours.",
    withProject: "Il part avec son projet.",
    notEmpty: (n: number) =>
      `${plural(n, "instance est", "instances sont")} encore dedans : supprimez-les, ou changez-les de groupe.`,

    networkOfGroup: (name: string) => `Celui du groupe : ${name}`,
    ownNetwork: "Celui du groupe, isolé",
  },
};
