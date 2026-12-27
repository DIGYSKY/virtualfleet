import type { Script, ScriptInput, ScriptRun } from "@/api/client";
import type { InstanceState } from "@/components/State";
import type { Locale } from "@/i18n/i18n";

/** What the chosen scripts ask for: two that use the same name share its value. */
export function inputsOf(scripts: readonly Pick<Script, "inputs">[]): ScriptInput[] {
  const out = new Map<string, ScriptInput>();
  for (const input of scripts.flatMap((s) => s.inputs)) {
    const known = out.get(input.name);
    out.set(
      input.name,
      known
        ? {
            name: input.name,
            description: known.description || input.description,
            default: known.default || input.default,
            required: known.required || input.required,
            secret: known.secret || input.secret,
          }
        : input,
    );
  }
  return [...out.values()];
}

export const runLooks: Record<ScriptRun["status"], InstanceState> = {
  waiting: "paused",
  running: "creating",
  succeeded: "running",
  failed: "failed",
  skipped: "stopped",
};

export type TemplateId = "docker" | "ssh" | "updates";
type Template = { name: string; text: string };

/** Scripts to start from. Their comments are read by people: they are in their language. */
export const templates = (locale: Locale): Record<TemplateId, Template> => {
  const say = (fr: string, en: string) => (locale === "fr" ? fr : en);
  return {
    docker: {
      name: "docker",
      text: `#!/bin/sh
# ${say("Installe Docker et Docker Compose, depuis le dépôt de leurs auteurs.", "Installs Docker and Docker Compose, from the repository of their authors.")}
# ${say("Pour Debian et Ubuntu.", "For Debian and Ubuntu.")}
# vf-input DOCKER_USER=: ${say("Compte qui pourra utiliser Docker, avec les droits d'un administrateur", "Account that may use Docker, with the rights of an administrator")}
set -eu
. /etc/os-release

apt-get update -q
apt-get install -qy ca-certificates curl
install -d -m 755 /etc/apt/keyrings
curl -fsSL --retry 3 -o /etc/apt/keyrings/docker.asc "https://download.docker.com/linux/$ID/gpg"
cat > /etc/apt/sources.list.d/docker.sources <<EOF
Types: deb
URIs: https://download.docker.com/linux/$ID
Suites: $VERSION_CODENAME
Components: stable
Signed-By: /etc/apt/keyrings/docker.asc
EOF
apt-get update -q
apt-get install -qy docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin

if [ -n "\${DOCKER_USER:-}" ]; then
	usermod -aG docker "$DOCKER_USER"
fi
docker version
`,
    },
    ssh: {
      name: "ssh-keys-only",
      text: `#!/bin/sh
# ${say("N'accepte plus que les clés SSH : ni mot de passe, ni compte root.", "Only accepts SSH keys: no password, and no root account.")}
set -eu

# ${say("Sans clé, plus personne n'entrerait.", "Without a key, nobody could enter any more.")}
if ! find /home -path '*/.ssh/authorized_keys' -size +0 | grep -q .; then
	echo "${say("Aucune clé SSH dans cette VM : rien n'a été changé.", "There is no SSH key in this VM: nothing was changed.")}" >&2
	exit 1
fi

# ${say("Le premier fichier lu l'emporte.", "The first file that is read wins.")}
cat > /etc/ssh/sshd_config.d/10-keys-only.conf <<EOF
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
EOF
install -d -m 755 /run/sshd
sshd -t
systemctl try-reload-or-restart ssh || systemctl try-reload-or-restart sshd
`,
    },
    updates: {
      name: "auto-updates",
      text: `#!/bin/sh
# ${say("Installe seul les correctifs de sécurité, chaque jour.", "Installs the security fixes by itself, every day.")}
# ${say("Pour Debian et Ubuntu.", "For Debian and Ubuntu.")}
# vf-input REBOOT_AT=: ${say("Heure de redémarrage si un correctif le demande, par exemple 04:00. Vide : jamais", "When to restart if a fix needs it, such as 04:00. Empty: never")}
set -eu

apt-get update -q
apt-get install -qy unattended-upgrades
cat > /etc/apt/apt.conf.d/20auto-upgrades <<EOF
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
EOF
if [ -n "\${REBOOT_AT:-}" ]; then
	cat > /etc/apt/apt.conf.d/52reboot <<EOF
Unattended-Upgrade::Automatic-Reboot "true";
Unattended-Upgrade::Automatic-Reboot-Time "$REBOOT_AT";
EOF
fi
systemctl enable --now unattended-upgrades
`,
    },
  };
};
