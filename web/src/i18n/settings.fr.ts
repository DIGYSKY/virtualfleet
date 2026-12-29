import type { SectionId, SettingKey } from "@/app/settings";

export type FieldText = {
  label: string;
  hint?: string;
  /** Shown when the format is wrong. */
  example?: string;
  /** The words of each value of a choice. */
  options?: Record<string, string>;
};

const plural = (n: number, one: string, many: string) => `${n} ${n > 1 ? many : one}`;

const sections: Record<SectionId, string> = {
  identity: "Identité",
  system: "Système",
  image: "Image",
  resources: "Ressources",
  disks: "Stockage",
  network: "Réseau",
  access: "Accès",
  scripts: "Scripts",
  boot: "Démarrage",
  hardware: "Matériel et affichage",
  protection: "Protection",
  volumes: "Volumes",
  variables: "Variables d'environnement",
  execution: "Exécution",
  health: "Contrôle de santé",
  rights: "Droits et matériel",
};

const fields: Record<SettingKey, FieldText> = {
  description: { label: "Description" },
  tags: { label: "Étiquettes", hint: "Séparées par des virgules.", example: "web, essai" },
  source: {
    label: "Source",
    options: {
      image: "Image prête à démarrer",
      iso: "ISO d'installation",
      disk: "Disque existant",
      network: "Réseau (PXE)",
    },
  },
  os: { label: "Type de système", options: { linux: "Linux", windows: "Windows", other: "Autre" } },
  pull: {
    label: "Téléchargement",
    options: { missing: "Si l'image manque", always: "À chaque création", never: "Jamais" },
  },
  cpu_model: {
    label: "Modèle de processeur",
    options: {
      host: "Identique au nœud",
      "x86-64-v3": "x86-64-v3",
      "x86-64-v2": "x86-64-v2, plus compatible",
    },
  },
  cpu_topology: {
    label: "Répartition des cœurs",
    options: { cores: "1 socket, n cœurs", sockets: "1 socket par vCPU", threads: "2 threads par cœur" },
  },
  cpu_limit: { label: "Plafond processeur, en %", hint: "Vide, aucun plafond." },
  cpuset: { label: "Cœurs réservés", hint: "Par exemple 2-3 ou 0,2.", example: "2-3" },
  cpu_priority: {
    label: "Priorité processeur",
    options: { low: "Basse", normal: "Normale", high: "Haute" },
  },
  memory_min: {
    label: "Mémoire minimale",
    hint: "Jusqu'où le nœud peut en reprendre. Par exemple 512 Mo.",
  },
  swap: { label: "Mémoire d'échange", hint: "Autant que la mémoire par défaut, 0 pour aucune." },
  pids: { label: "Processus au plus", hint: "Vide, aucune limite." },
  shared_memory: { label: "Mémoire partagée", hint: "64 Mo par défaut." },
  log_size: { label: "Taille d'un fichier de journal", hint: "10 Mo par défaut, 0 pour aucune limite." },
  log_files: { label: "Fichiers de journal gardés", hint: "3 par défaut." },
  balloon: { label: "Mémoire ajustable à chaud", hint: "Le nœud récupère la mémoire inutilisée." },
  huge_pages: {
    label: "Grandes pages mémoire",
    hint: "Plus rapide, mais le nœud doit en avoir mis de côté.",
  },
  nested: {
    label: "Virtualisation imbriquée",
    hint: "Pour des VM que l'on gère soi-même à l'intérieur.",
  },
  containers_inside: {
    label: "Gérer des conteneurs dans cette VM",
    hint: "Installe Docker au premier démarrage. Pour une VM déjà créée, sa fiche donne un script à lancer.",
  },
  vms_inside: {
    label: "Gérer des VM dans cette VM",
    hint: "Installe libvirt et active la virtualisation imbriquée. Sur un processeur AMD, cette VM ne pourra être ni déplacée ni sauvegardée en marche.",
  },
  docker_inside: {
    label: "Docker dans ce conteneur",
    hint: "Son propre Docker, avec ses données dans un volume. Donne au conteneur tous les droits sur le nœud.",
  },
  disk_format: {
    label: "Format",
    options: { qcow2: "qcow2, avec instantanés", raw: "raw, plus rapide" },
  },
  disk_bus: {
    label: "Contrôleur",
    options: { virtio: "VirtIO", scsi: "VirtIO SCSI", sata: "SATA, plus compatible" },
  },
  disk_cache: {
    label: "Cache",
    options: { none: "Aucun", writeback: "Écriture différée", writethrough: "Écriture directe" },
  },
  disk_iops: { label: "Opérations par seconde au plus", hint: "Sur chaque disque. Vide, aucune limite." },
  discard: { label: "Rendre l'espace libéré au pool" },
  share_network: {
    label: "Partager le réseau d'un conteneur",
    hint: "Celui d'un VPN par exemple : les ports se règlent alors sur lui.",
  },
  ip: {
    label: "Adresse IPv4 fixe",
    hint: "Vide, le réseau la choisit.",
    example: "192.168.150.20/24 pour une VM, 172.20.0.5 pour un conteneur",
  },
  gateway: { label: "Passerelle", example: "192.168.150.1" },
  ip6: {
    label: "Adresse IPv6 fixe",
    hint: "Vide, le réseau la choisit s'il donne de l'IPv6.",
    example: "2001:db8::20/64 pour une VM, fd12::20 pour un conteneur",
  },
  gateway6: { label: "Passerelle IPv6", hint: "Vide, le réseau l'annonce lui-même.", example: "fe80::1" },
  reserved_ip: {
    label: "Adresse réservée",
    hint: "Le réseau la donne toujours à cette VM, sans rien changer dans la VM. Pas sur un pont : c'est alors le routeur qui la réserve.",
    example: "192.168.122.20",
  },
  firewall: {
    label: "Pare-feu",
    hint: "Il refuse ce qui arrive, sauf du nœud et de ses points d'entrée.",
    options: { auto: "Selon le réseau", on: "Actif", off: "Inactif" },
  },
  open: {
    label: "Ports ouverts dans le pare-feu",
    hint: "Séparés par des virgules, en TCP sauf mention contraire. Vide, tout est fermé.",
    example: "22, 53/udp, 8000-8010",
  },
  dns: { label: "Serveurs DNS", hint: "Séparés par des virgules.", example: "9.9.9.9, 1.1.1.1" },
  mac: { label: "Adresse MAC", hint: "Vide, VirtualFleet la choisit.", example: "52:54:00:12:34:56" },
  nic_model: { label: "Carte réseau", options: { virtio: "VirtIO", e1000e: "Intel, plus compatible" } },
  mtu: { label: "MTU", hint: "Entre 576 et 9216. Vide, celui du réseau." },
  rate: { label: "Débit maximal, en Mbit/s", hint: "Dans chaque sens. Vide, aucune limite." },
  hostname: { label: "Nom d'hôte", hint: "Vide, le nom de l'instance.", example: "serveur ou serveur.lan" },
  timezone: { label: "Fuseau horaire", hint: "Par exemple Europe/Paris.", example: "Europe/Paris" },
  packages: {
    label: "Paquets à installer",
    hint: "Séparés par des virgules, au premier démarrage.",
    example: "git, htop",
  },
  ssh_password: { label: "Accepter le mot de passe en SSH" },
  upgrade: { label: "Mettre le système à jour au premier démarrage" },
  cloud_config: {
    label: "Configuration cloud-init",
    hint: "S'ajoute à ce que VirtualFleet prépare, au format YAML.",
  },
  firmware: { label: "Micrologiciel", options: { uefi: "UEFI", bios: "BIOS" } },
  boot: { label: "Premier support", options: { disk: "Disque", cdrom: "CD-ROM", network: "Réseau" } },
  machine: { label: "Type de machine", options: { q35: "q35", i440fx: "i440fx, plus ancien" } },
  after: {
    label: "Démarre après",
    hint: "Quand plusieurs démarrent : un groupe, ou les VM avec le nœud. Elle attend que celles-ci soient prêtes.",
  },
  delay: {
    label: "Délai avant de démarrer, en secondes",
    hint: "Compté après celles qui la précèdent. Vide, aucun.",
  },
  autostart: { label: "Démarrer avec le nœud" },
  secure_boot: { label: "Secure Boot", hint: "Refuse un système qui n'est pas signé." },
  tpm: { label: "Puce TPM 2.0", hint: "Exigée par Windows 11." },
  video: {
    label: "Carte graphique",
    hint: "La carte standard laisse souvent l'écran noir avec le micrologiciel UEFI. Sans carte, désactivez aussi la console série avec une image Debian.",
    options: { std: "Standard", virtio: "VirtIO", none: "Aucune" },
  },
  pci: {
    label: "Cartes PCI du nœud",
    hint: "Par exemple 0000:01:00.0. Le nœud ne les a plus tant que la VM tourne.",
    example: "0000:01:00.0",
  },
  usb: { label: "Appareils USB du nœud", hint: "Par exemple 1a86:55d4.", example: "1a86:55d4" },
  vnc: { label: "Écran distant" },
  serial: { label: "Console série" },
  agent: {
    label: "Agent invité QEMU",
    hint: "Pour un arrêt propre et une adresse IP visible. Installé au premier démarrage.",
  },
  command: {
    label: "Commande",
    hint: "Remplace celle de l'image. Les guillemets gardent les espaces.",
  },
  entrypoint: { label: "Point d'entrée", hint: "Remplace celui de l'image." },
  run_as: {
    label: "Utilisateur",
    hint: "Vide, celui de l'image. Par exemple 1000:1000.",
    example: "1000:1000",
  },
  directory: { label: "Répertoire de travail", example: "/app" },
  on_crash: {
    label: "Après un plantage",
    options: { restart: "Redémarrer", stop: "Laisser arrêtée", dump: "Garder une image mémoire" },
  },
  stop_timeout: {
    label: "Délai d'arrêt propre, en secondes",
    hint: "Ensuite, l'arrêt est forcé. 30 par défaut.",
  },
  init: { label: "Processus d'initialisation", hint: "Termine les processus abandonnés." },
  read_only: { label: "Système de fichiers en lecture seule", hint: "Seuls les volumes sont modifiables." },
  protected: { label: "Empêcher la suppression" },
  watchdog: { label: "Redémarrer si le système ne répond plus" },
  runner: {
    label: "Laisser VirtualFleet y exécuter des scripts",
    hint: "En administrateur, sans passer par le réseau. Seulement à la création.",
  },
  health_command: {
    label: "Commande de contrôle",
    hint: "Vide, le contrôle de l'image. « none » le désactive.",
  },
  health_interval: { label: "Intervalle, en secondes", hint: "30 par défaut." },
  health_retries: { label: "Échecs avant alerte", hint: "3 par défaut." },
  capabilities: {
    label: "Capacités ajoutées",
    hint: "Par exemple NET_ADMIN, SYS_TIME.",
    example: "NET_ADMIN, SYS_TIME",
  },
  devices: { label: "Périphériques du nœud", hint: "Par exemple /dev/ttyUSB0.", example: "/dev/ttyUSB0" },
  gpu: {
    label: "Processeur graphique",
    options: { "": "Aucun", dri: "Intel ou AMD (/dev/dri)", nvidia: "NVIDIA" },
  },
  no_new_privileges: {
    label: "Interdire l'élévation de privilèges",
    hint: "Un programme ne peut pas obtenir plus de droits, par exemple avec sudo.",
  },
  privileged: {
    label: "Mode privilégié",
    hint: "Donne au conteneur un accès complet au nœud.",
  },
};

/** What can be chosen about an instance, to create it and to change it. */
export const settingsFr = {
  config: {
    sections,
    fields,
    /** The settings of the standard mode, as the API names them. */
    others: {
      name: "Nom",
      image: "Image",
      group: "Groupe",
      vcpu: "Processeur",
      memory: "Mémoire",
      disk: "Disque",
      disks: "Autres disques",
      network: "Réseau",
      nics: "Autres réseaux",
      ports: "Ports publiés",
      volumes: "Volumes",
      env: "Variables d'environnement",
      env_secrets: "Variables prises dans un secret",
      file_secrets: "Secrets remis dans un fichier",
      restart: "Redémarrage",
      user: "Utilisateur",
      pool: "Pool",
      health_check: "Contrôle de santé",
      inside: "Instances à l'intérieur",
      ssh_keys: "Clés SSH publiques",
      password: "Mot de passe",
      aliases: "Autres noms sur le réseau",
      hosts: "Noms ajoutés à /etc/hosts",
      tmpfs: "Dossiers en mémoire",
      drop_capabilities: "Capacités retirées",
      ulimits: "Limites du système",
      sysctls: "Réglages du noyau",
      stop_signal: "Signal d'arrêt",
    } as Record<string, string>,
    readOnly: "lecture seule",
    nav: "Sections",
    edited: (n: number) => plural(n, "réglage modifié", "réglages modifiés"),
    changed: (n: number) => plural(n, "réglage avancé modifié", "réglages avancés modifiés"),
    reset: "Tout remettre par défaut",
    size: "Taille",
    pool: "Pool",
    usualPool: "Par défaut",
    freeIn: (pool: string, free: string) => `${pool}, ${free} libres`,
    isoName: "Adresse de l'ISO, ou son nom dans un pool",
    diskName: "Disque existant",
    diskHint: "Le pool et le nom, par exemple nvme/ancien.qcow2. VirtualFleet l'utilise sur place.",
    noImage: "Une VM qui démarre par le réseau n'a pas d'image.",
    noAccess: "Les clés SSH et le mot de passe ne peuvent pas changer pour l'instant",
    whyNoAccess: {
      off: "C'est l'agent invité de la VM qui les change : démarrez-la d'abord.",
      silent:
        "L'agent invité ne répond pas dans la VM. Si elle vient de démarrer, attendez un peu. Sinon, installez-le depuis sa console, par exemple avec « sudo apt install qemu-guest-agent ».",
      none: "La VM n'a pas de lien avec son agent invité. Activez « Agent invité QEMU » dans les réglages avancés, redémarrez-la, puis installez-y qemu-guest-agent.",
    } as Record<string, string>,
    newPassword: (account?: string) =>
      account ? `Nouveau mot de passe de ${account}` : "Nouveau mot de passe du compte",
    newPasswordHint:
      "Vide, il ne change pas. Il sert dans la console ; SSH l'accepte seulement si c'était prévu à la création.",
    changeKeysHint:
      "Une par ligne. Celles ajoutées dans la VM sans VirtualFleet ne sont pas listées, et restent.",
    noCloudInit:
      "Sans image prête à démarrer, le compte, les clés et le réseau se règlent pendant l'installation du système.",
    extraDisk: (n: number) => `Disque ${n}`,
    diskSize: "Taille",
    diskSizeHint: "Par exemple 50 Go.",
    addDisk: "Ajouter un disque",
    disksHint: "Un disque ajouté arrive vide, à formater dans la VM.",
    detached: "Un disque retiré est détaché. Ses données restent dans le pool.",
    nic: (n: number) => `Carte ${n}`,
    nicNetwork: "Reliée à",
    addNic: "Ajouter une carte réseau",
    otherNetworks: "Autres réseaux",
    otherNetwork: (n: number) => `Autre réseau ${n}`,
    networkName: "Réseau",
    addNetwork: "Relier à un autre réseau",
    otherNetworksHint:
      "Le conteneur y joint les autres par leur nom. Relier ou détacher se fait sans le redémarrer.",
    vmPort: "Port de la VM",
    firewallHint:
      "Il refuse ce qui arrive, sauf du nœud et de ses points d'entrée. Selon le réseau : actif dès que d'autres machines peuvent joindre la VM.",
    exposed: {
      closed: {
        title: "Cette VM a sa propre adresse, et son pare-feu ferme tout",
        text: "Indiquez les ports à ouvrir, 22 pour SSH par exemple. Le nœud et ses points d'entrée l'atteignent toujours.",
      },
      open: {
        title: "Aucun pare-feu ne protège cette VM",
        text: "Les autres machines du réseau atteignent tous ses ports, et Internet aussi en IPv6 si le routeur ne filtre pas.",
      },
      blind: {
        title: "Aucun pare-feu ne protège cette VM",
        text: "Ce réseau passe directement par une carte réseau, où VirtualFleet ne peut rien filtrer. Les autres machines du réseau atteignent tous ses ports, et Internet aussi en IPv6 si le routeur ne filtre pas.",
      },
    },
    noContainer: "Aucun, le conteneur a son réseau",
    sharing: (n: string) => `Le réseau, les ports et les noms se règlent sur ${n}.`,
    addAfter: "Ajouter une instance",
    removeAfter: (name: string) => `Ne plus attendre ${name}`,
    afterwards: "Après la création",
    nodeMemory: "Mémoire du nœud",
    poolUse: (pool: string) => `Pool ${pool}`,
    used: "Déjà utilisé",
    added: { vm: "Cette VM", ctr: "Ce conteneur" },
    tooMuchMemory: (free: string) => `Il ne reste que ${free} de mémoire sur le nœud`,
    tooMuchDisk: (pool: string) => `Le pool ${pool} n'a pas assez de place`,
    thin: "Un disque n'occupe que ce que la VM y écrit, mais il pourrait un jour manquer de place.",
    privilegedTitle: "Ce conteneur pourra prendre le contrôle du nœud",
    privilegedHint: "Pour isoler ce travail, créez plutôt une VM.",
    dockerTitle: "Avec Docker dedans, ce conteneur a tous les droits sur le nœud",
    dockerHint: "Une VM qui gère des conteneurs rend le même service, et reste isolée du nœud.",
    dockerImage: "Vide, l'image officielle de Docker.",
    windows: "Windows ne connaît pas VirtIO sans ses pilotes : SATA et la carte Intel sont choisis d'office.",
    mistakes: {
      format: (example: string) => `Format attendu : ${example}.`,
      size: "Donnez un nombre et son unité, par exemple 512 Mo ou 2 Go.",
      whole: "Donnez un nombre entier.",
      tooSmall: "Cette valeur est trop petite.",
      tooBig: "Cette valeur est trop grande.",
      odd: "Deux threads par cœur demandent un nombre pair de vCPU.",
      overMemory: "La mémoire minimale dépasse la mémoire de la VM.",
    },
    usual: "par défaut",
    none: "aucun",
    yes: "Oui",
    no: "Non",
    hidden: "modifiée",
  },
  change: {
    title: (n: string) => `Modifier ${n}`,
    adminOnly: "Les réglages ne sont lisibles que par les administrateurs.",
    fixed:
      "Ce qui ne se choisit qu'à la création n'apparaît pas ici : système, compte, adresse, micrologiciel.",
    plan: "Ce qui va changer",
    nothing: "Rien n'est modifié pour l'instant.",
    checking: "Vérification…",
    refused: "Ce changement est refusé",
    /** Between two values, for a screen reader too. */
    becomes: "devient",
    effect: { live: "tout de suite", restart: "au redémarrage", recreate: "dans un nouveau conteneur" },
    when: "Pour ce qui demande un redémarrage",
    now: "Redémarrer maintenant",
    later: "Au prochain démarrage",
    interrupts: (names: string[]) =>
      names.length > 1
        ? `Vont s'arrêter un moment : ${names.join(", ")}`
        : `${names[0]} va s'arrêter un moment`,
    replaced: "Le conteneur va être remplacé",
    recreate:
      "Le conteneur est remplacé par un nouveau, avec ses volumes. Les fichiers écrits ailleurs que dans un volume sont perdus.",
    submit: "Enregistrer",
    submitRestart: "Enregistrer et redémarrer",
    submitRecreate: "Enregistrer et recréer",
  },
  clone: {
    title: (n: string) => `Cloner ${n}`,
    body: {
      vm: "La copie a ses propres disques, une nouvelle adresse et un nouveau nom d'hôte. Elle démarre aussitôt.",
      ctr: "La copie a ses propres volumes, avec les mêmes données. Elle démarre aussitôt.",
    },
    ports: {
      vm: "Les ports du nœud restent à l'original.",
      ctr: "Docker choisit d'autres ports du nœud pour la copie.",
    },
    devices: "Les appareils du nœud restent à l'original.",
    folders: (list: string) => `Ces dossiers du nœud sont partagés avec l'original : ${list}`,
    running: (n: string) => `${n} doit être arrêtée`,
    runningHint: "Ce qu'elle écrit pendant la copie serait abîmé.",
    stop: "Arrêter puis continuer",
    stopping: "Arrêt en cours",
    name: "Nom de la copie",
    suffix: "copie",
    submit: "Cloner",
    refused: "La copie est refusée",
  },
  drift: {
    missing: "Le moteur ne la connaît plus",
    renamed: (name: string) => `Renommée en ${name}`,
    instead: (now: string, wanted: string) => `${now} au lieu de ${wanted}`,
    setting: (label: string, now: string, wanted: string) => `${label} : ${now} au lieu de ${wanted}`,
    accept: "Accepter",
    restore: "Rétablir",
    accepted: (n: string) => `Les réglages actuels de ${n} sont acceptés`,
    variables: (n: number) => plural(n, "variable différente", "variables différentes"),
    acceptTitle: (n: string) => `Accepter les réglages de ${n} ?`,
    acceptHint: "VirtualFleet attendra désormais ces valeurs. L'instance ne change pas.",
    restoreTitle: (n: string) => `Rétablir ${n} ?`,
    restoreHint: "Accepter garde l'instance comme elle est. Rétablir lui rend ce que VirtualFleet connaît.",
  },
  pending: {
    title: "Des réglages attendent le prochain démarrage",
    hint: "L'instance tourne encore avec les anciens.",
  },
  isProtected: "Protégée",
  protectedHint: "Cette instance est protégée contre la suppression.",
  raiseMemory: (size: string, start: boolean) => `Passer à ${size}${start ? " et démarrer" : ""}`,
};
