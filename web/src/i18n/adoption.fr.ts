/** Taking over the instances that VirtualFleet did not create: the French catalog. */
export const adoptionFr = {
  adoption: {
    title: "Adopter des instances externes",
    open: "Adopter des instances",
    choose: "À adopter",
    project: (name: string) => `Projet Compose ${name}`,
    others: "Hors d'un projet",
    alone: "Indépendant",
    sharedWith: (names: string) => `Partage son réseau avec ${names}`,
    through: (name: string) => `Passe par le réseau de ${name}`,
    orphan: "Marquée par VirtualFleet, mais inconnue de lui",
    nothing: "Toutes les instances de ce nœud sont déjà gérées par VirtualFleet.",
    group: "Groupe d'arrivée",
    pick: "Choisissez au moins une instance pour voir son plan.",
    failed: "Le plan n'a pas pu être établi",
    recreated: "Recréés",
    recreatedHint: "Docker ne peut pas marquer un conteneur existant : VirtualFleet en crée un identique.",
    container: "Conteneur",
    instance: "Instance",
    what: "Ce qui se passe",
    pause: "Coupure estimée",
    noPause: "Aucune",
    first: (names: string, several: boolean) =>
      `Recréé avant ${names}, ${several ? "coupés" : "coupé"} pendant ce temps.`,
    after: (holder: string) =>
      `Recréé seulement quand ${holder} fonctionne : son trafic ne passe jamais ailleurs.`,
    turn: "Recréé à son tour.",
    stopped: "Recréé, et laissé arrêté.",
    marked: "Reprises sur place",
    markedHint: "VirtualFleet les marque sans les recréer.",
    keepsRunning: "Rien ne s'arrête.",
    renames: "S'arrête et redémarre pour changer de nom.",
    renamed: "Renommées",
    renamedHint: "Leur nom actuel ne peut pas être gardé.",
    current: "Nom actuel",
    reason: "Raison",
    next: "Nouveau nom",
    nextOf: (name: string) => `Nouveau nom de ${name}`,
    reasons: {
      underscore: "Le tiret bas n'est pas permis.",
      upper: "Les majuscules ne sont pas permises.",
      start: "Un nom commence par une lettre.",
      other: "Il ne suit pas les règles de VirtualFleet.",
      chosen: "Une autre instance le porte, ou un autre a été choisi.",
    },
    kept: "Repris sans changement",
    keptOwned: (names: string) =>
      `Aucune donnée n'est copiée ni déplacée. VirtualFleet avait créé ${names} : supprimer l'instance les effacera, sauf choix contraire. Le reste ne sera jamais effacé.`,
    keptHint:
      "Aucune donnée n'est copiée ni déplacée. VirtualFleet ne les effacera pas, même avec l'instance.",
    item: "Élément",
    usedBy: "Utilisé par",
    type: "Type",
    types: {
      volume: "Volume",
      folder: "Dossier du nœud",
      disk: "Disque",
      port: "Port publié",
      env: "Environnement",
      file: "Fichier",
      network: "Réseau",
      container: "Conteneur",
    },
    anonymous: "Volume sans nom",
    variables: (n: number) => (n > 1 ? `${n} variables` : "1 variable"),
    left: "Laissés tels quels",
    leftHint: "VirtualFleet ne les gère pas et ne les supprime pas.",
    know: "À savoir",
    compose:
      "Ne plus lancer « docker compose up » sur ce projet sans en retirer ces services : des doublons seraient créés.",
    network: "Les conteneurs adoptés y restent.",
    networkRest: "Garde aussi les conteneurs qui ne sont pas adoptés.",
    rest: "Reste externe, en lecture seule.",
    lost: (name: string, n: number) =>
      `${name} perdra ${n > 1 ? `${n} fichiers écrits` : "un fichier écrit"} hors de ses volumes`,
    lostHint: (files: string) =>
      `Par exemple : ${files}. Pour les garder, copiez-les d'abord dans un volume ou un dossier du nœud.`,
    moved: (name: string) => `${name} garde la version de son image`,
    movedHint: (image: string) =>
      `Une autre version de ${image} est déjà sur le nœud. La copie ne la prend pas.`,
    unusual: (name: string) => `${name} garde un réglage que VirtualFleet refuserait à une nouvelle instance`,
    cut: "Coupure prévue",
    cutHint: "Au plus par instance, estimée. Les instances passent l'une après l'autre.",
    cutNone: "Rien ne s'arrête.",
    safe: "Si une étape échoue",
    safeHint:
      "Les anciens conteneurs restent sur le nœud, arrêtés, jusqu'à la fin. Il est donc possible de revenir en arrière.",
    safeMarked: "Rien n'est effacé : il est possible de revenir en arrière.",
    problems: {
      needs_holder: (name: string, other: string) =>
        other
          ? `${name} passe par le réseau de ${other}. Il faut les adopter ensemble, sinon ${name} perd son accès.`
          : `${name} passe par le réseau d'un conteneur qui n'existe plus.`,
      needs_sharer: (name: string, other: string) =>
        `${other} passe par le réseau de ${name}. Il faut les adopter ensemble, sinon ${other} perd son accès.`,
      used_by_virtualfleet: (name: string, other: string) =>
        `${other}, créé par VirtualFleet, passe par le réseau de ${name}. Donnez-lui d'abord un autre réseau.`,
      name: (name: string) => `Le nouveau nom de ${name} n'est pas valable.`,
      name_taken: (name: string, other: string) => `Le nom ${other}, choisi pour ${name}, est déjà pris.`,
      group: (name: string) =>
        name
          ? `Le groupe choisi ne peut pas recevoir ${name} : il est isolé, ou son quota serait dépassé. Prenez-en un autre.`
          : "Le groupe choisi ne peut pas les recevoir.",
      swarm: (name: string) => `Docker Swarm gère ${name}, et en créerait un autre.`,
      auto_remove: (name: string) => `${name} est fait pour disparaître dès qu'il s'arrête.`,
      shares_more: (name: string) => `${name} utilise les processus ou la mémoire d'un autre conteneur.`,
      paused: (name: string) => `${name} est en pause. Il faut d'abord le reprendre, ou l'arrêter.`,
      transient: (name: string) => `libvirt oublie ${name} dès son arrêt. Il faut d'abord l'enregistrer.`,
    },
    addToo: (name: string) => `Choisir aussi ${name}`,
    blocked: "L'adoption ne peut pas commencer",
    withoutApply: "Sans --apply, la commande affiche le plan sans rien changer.",
    accept: (n: number) =>
      n > 1
        ? `J'accepte ce plan et la coupure de ces ${n} instances`
        : "J'accepte ce plan et la coupure de cette instance",
    acceptCalm: "J'accepte ce plan",
    mustAccept: "Acceptez d'abord le plan.",
    submit: (n: number) => (n > 1 ? `Adopter ${n} instances` : "Adopter l'instance"),
    refused: "L'adoption n'a pas commencé",
    status: {
      running: "Adoption en cours",
      paused: "Adoption en pause",
      done: "Adoption terminée",
      undone: "Retour arrière terminé",
    },
    undoing: "Retour arrière en cours",
    undoPaused: "Retour arrière en pause",
    background: "Vous pouvez fermer cette fenêtre : l'adoption continue sur le nœud.",
    done: (n: number, group: string) =>
      n > 1
        ? `VirtualFleet gère maintenant ${n} instances de plus, dans le groupe ${group}.`
        : `VirtualFleet gère maintenant une instance de plus, dans le groupe ${group}.`,
    undone: "Tout est comme avant l'adoption.",
    stays: (names: string) =>
      `Le reste est comme avant l'adoption, mais l'original n'existe plus pour ${names}. VirtualFleet garde donc sa copie.`,
    steps: "Étapes",
    step: {
      recreate: (name: string) => `${name} recréé et vérifié`,
      mark: (name: string) => `${name} repris sur place`,
      clean: "Anciens conteneurs supprimés",
      settle: "Adoption confirmée",
      release: (name: string) => `${name} remis comme avant`,
    },
    progress: { waiting: "En attente", doing: "En cours", done: "Fait", failed: "Échec" },
    broke: {
      adopt: (name: string) => `${name} n'a pas pu être adopté`,
      settle: (name: string) => `L'ancien conteneur de ${name} n'a pas pu être supprimé`,
      release: (name: string) => `${name} n'a pas pu être remis comme avant`,
    },
    already: (names: string, several: boolean) =>
      several ? `${names} sont déjà adoptés et fonctionnent.` : `${names} est déjà adopté et fonctionne.`,
    untouched: (names: string, several: boolean) =>
      several ? `${names} n'ont pas été touchés.` : `${names} n'a pas été touché.`,
    intact: (name: string) => `L'ancien conteneur ${name} est intact, mais arrêté.`,
    allWork: "Toutes les instances adoptées fonctionnent.",
    undo: "Tout remettre comme avant",
    retry: (name: string) => `Réessayer ${name}`,
    logs: "Voir les journaux",
    see: "Voir les instances",
    follow: "Voir le suivi",
    pausedNotice: "Une étape a échoué. Il faut choisir : réessayer, ou revenir en arrière.",
    and: " et ",
  },
};
