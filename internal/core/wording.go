package core

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/notify"
)

const saidError = 300 // characters of a cause that leave the node

// tell says what an alert is about, away from the interface.
func (a AlertData) tell(lang notify.Language) (title, text string) {
	if lang == notify.French {
		title, text = a.french()
	} else {
		title, text = a.english()
	}
	if r := []rune(text); len(r) > saidError {
		text = string(r[:saidError-1]) + "…"
	}
	return title, text
}

func (a AlertData) english() (string, string) {
	entrypoint := "The entrypoint " + a.Entrypoint
	if a.Entrypoint == "" {
		entrypoint = "The interface of VirtualFleet"
	}
	switch a.Kind {
	case StoppedAlert:
		title := a.Instance + " stopped unexpectedly"
		if a.Restarted {
			title = a.Instance + " stopped, then restarted by itself"
		}
		switch a.Reason {
		case OutOfMemory:
			return title, "It ran out of memory."
		case ExitError:
			return title, fmt.Sprintf("Its program ended with an error (code %d).", a.ExitCode)
		case Crash:
			return title, "The VM crashed."
		}
		return title, ""
	case HealthAlert:
		return "The health check of " + a.Instance + " fails", ""
	case DriftAlert:
		return a.Instance + " is no longer as asked", a.Drift
	case StorageAlert:
		return fmt.Sprintf("The storage %s is %d%% full", a.Storage, a.Percent), ""
	case MemoryAlert:
		return fmt.Sprintf("The node uses %d%% of its memory", a.Percent), ""
	case OperationAlert:
		return fmt.Sprintf("An operation failed on %s: %s", a.Instance, a.Action), a.Error
	case CertificateAlert:
		switch {
		case a.ExpiresAt.IsZero():
			return entrypoint + " has no certificate", a.Error
		case a.Critical:
			return entrypoint + ": its certificate has expired", a.Error
		default:
			return entrypoint + ": its certificate expires on " + a.ExpiresAt.Format(time.DateOnly), a.Error
		}
	case EntrypointAlert:
		if a.Error != "" {
			return entrypoint + " is closed", a.Error
		}
		return entrypoint + " has no instance that answers", ""
	case DeploymentAlert:
		return fmt.Sprintf("Version %d of %s did not go online", a.Release, a.App), ""
	case RepositoryAlert:
		return "The repository of " + a.App + " cannot be read", ""
	case VersionAlert:
		return "A new version of " + a.App + " waits to be accepted", ""
	case SuggestionAlert:
		return "The repository of " + a.App + " asks for new settings", "Nothing changes unless you agree."
	case ScriptAlert:
		return fmt.Sprintf("The script %s failed in %s", a.Script, a.Instance), ""
	case RoutineAlert:
		return "The routine " + a.Routine + " failed", a.Error
	case SubdomainAlert:
		if a.Error == "" {
			return "The records of " + a.Host + " were changed at the provider", ""
		}
		return "The subdomain " + a.Host + " cannot be changed", a.Error
	case FirewallAlert:
		return "The firewall does not protect the VMs that ask for it", a.Error
	case BackupAlert:
		switch {
		case a.Instance == "":
			return "The backups of the schedule " + a.Schedule + " cannot run", a.Error
		case a.Type == "":
			return "The backup of the state of VirtualFleet" + before(" to ", a.Destination) + " failed, or is damaged", a.Error
		}
		if a.Trial {
			return "A copy of " + a.Instance + " made from its backup does not work", "The copy had no network and nothing of the node, which may be why: " + a.Error
		}
		if a.Export {
			return "The backup of " + a.Instance + " has no export", "Its files were copied, but not what it should have exported before: " + a.Error
		}
		return "The backup of " + a.Instance + before(" to ", a.Destination) + " failed, or is damaged", a.Error
	case ChannelAlert:
		return "The notifications no longer go through " + a.Channel, a.Error
	case ImageAlert:
		return "A newer version exists for " + a.Images, "Nothing changes unless you update " + a.Containers + "."
	case ApprovalAlert:
		return "The agent " + a.Agent + " waits for your approval", "It asks for " + a.Request + before(" on ", a.Target) + ". Nothing is done until an administrator accepts."
	case SecurityAlert:
		return "The node has something serious to correct", a.points(map[PointKind]string{
			DatabaseExposed: "The whole Internet may reach the database %s.", DockerExposed: "Other machines may give orders to Docker.",
			ContainerControl: "%s controls the node, and the Internet may reach it.", VMUnguarded: "%s has a public address and no firewall.",
		})
	case ConnectionsAlert:
		text := "Beyond that, it refuses the next ones."
		if !a.Pooled {
			text += " PgBouncer, in the settings of this app, shares them between your apps."
		}
		return fmt.Sprintf("The database %s has %d of its %d connections", a.App, a.Used, a.Limit), text
	}
	return string(a.Kind), a.Error
}

var frenchActions = map[instance.Action]string{
	instance.Create: "création", instance.Start: "démarrage", instance.Stop: "arrêt", instance.Restart: "redémarrage",
	instance.Delete: "suppression", instance.Change: "modification", instance.Clone: "copie", instance.Restore: "rétablissement",
	instance.Adopt: "adoption", instance.Settle: "fin d'adoption", instance.Release: "retour arrière",
	instance.Backup: "sauvegarde", instance.Recover: "restauration",
	instance.Snapshot: "instantané", instance.Revert: "retour à un instantané", instance.DropSnapshot: "suppression d'un instantané",
}

func (a AlertData) french() (string, string) {
	entrypoint := "Le point d'entrée " + a.Entrypoint
	if a.Entrypoint == "" {
		entrypoint = "L'interface de VirtualFleet"
	}
	switch a.Kind {
	case StoppedAlert:
		title := a.Instance + " s'est arrêtée sans qu'on le demande"
		if a.Restarted {
			title = a.Instance + " s'est arrêtée, puis a redémarré seule"
		}
		switch a.Reason {
		case OutOfMemory:
			return title, "La mémoire a manqué."
		case ExitError:
			return title, fmt.Sprintf("Son programme s'est terminé sur une erreur (code %d).", a.ExitCode)
		case Crash:
			return title, "La VM s'est arrêtée brutalement."
		}
		return title, ""
	case HealthAlert:
		return "Le contrôle de santé de " + a.Instance + " échoue", ""
	case DriftAlert:
		return a.Instance + " ne correspond plus à la demande", a.Drift
	case StorageAlert:
		return fmt.Sprintf("Stockage %s plein à %d %%", a.Storage, a.Percent), ""
	case MemoryAlert:
		return fmt.Sprintf("Mémoire du nœud à %d %%", a.Percent), ""
	case OperationAlert:
		return fmt.Sprintf("Échec sur %s : %s", a.Instance, cmp.Or(frenchActions[a.Action], string(a.Action))), a.Error
	case CertificateAlert:
		switch {
		case a.ExpiresAt.IsZero():
			return entrypoint + " n'a pas de certificat", a.Error
		case a.Critical:
			return entrypoint + " : son certificat a expiré", a.Error
		default:
			return entrypoint + " : son certificat expire le " + a.ExpiresAt.Format("02/01/2006"), a.Error
		}
	case EntrypointAlert:
		if a.Error != "" {
			return entrypoint + " n'écoute pas", a.Error
		}
		return entrypoint + " n'a aucune instance qui répond", ""
	case DeploymentAlert:
		return fmt.Sprintf("La version %d de %s n'est pas en ligne", a.Release, a.App), "Son déploiement a échoué."
	case RepositoryAlert:
		return "Le dépôt de " + a.App + " ne se lit plus", ""
	case VersionAlert:
		return "Une nouvelle version de " + a.App + " attend votre accord", ""
	case SuggestionAlert:
		return "Le dépôt de " + a.App + " demande de nouveaux réglages", "Rien ne change sans votre accord."
	case ScriptAlert:
		return fmt.Sprintf("Le script %s a échoué dans %s", a.Script, a.Instance), ""
	case RoutineAlert:
		return "La routine " + a.Routine + " a échoué", a.Error
	case SubdomainAlert:
		if a.Error == "" {
			return a.Host + " a été modifié chez le fournisseur DNS", ""
		}
		return "Le sous-domaine " + a.Host + " ne peut pas être mis à jour", a.Error
	case FirewallAlert:
		return "Le pare-feu ne protège plus les VM qui le demandent", a.Error
	case BackupAlert:
		switch {
		case a.Instance == "":
			return "Les sauvegardes du plan " + a.Schedule + " ne peuvent pas se faire", a.Error
		case a.Type == "":
			return "La sauvegarde de l'état de VirtualFleet" + before(" vers ", a.Destination) + " a échoué, ou est abîmée", a.Error
		}
		if a.Trial {
			return "Une copie de " + a.Instance + " faite depuis sa sauvegarde ne marche pas", "La copie n'avait ni réseau ni accès au nœud, ce qui peut suffire à l'expliquer : " + a.Error
		}
		if a.Export {
			return "La sauvegarde de " + a.Instance + " n'a pas d'export", "Ses fichiers ont été copiés, mais pas l'export qui devait se faire avant : " + a.Error
		}
		return "La sauvegarde de " + a.Instance + before(" vers ", a.Destination) + " a échoué, ou est abîmée", a.Error
	case ChannelAlert:
		return "Les notifications ne passent plus par " + a.Channel, a.Error
	case ImageAlert:
		return "Une version plus récente existe pour " + a.Images, "Rien ne change sans votre accord. Concernés : " + a.Containers + "."
	case ApprovalAlert:
		return "L'agent " + a.Agent + " attend votre accord", "Demande : " + a.Request + before(" sur ", a.Target) + ". Rien ne se fait avant l'accord d'un administrateur."
	case SecurityAlert:
		return "Le serveur a un point de sécurité grave à corriger", a.points(map[PointKind]string{
			DatabaseExposed: "Tout Internet peut joindre la base de données %s.", DockerExposed: "D'autres machines peuvent donner des ordres à Docker.",
			ContainerControl: "%s contrôle le serveur, et Internet peut le joindre.", VMUnguarded: "%s a une adresse publique et pas de pare-feu.",
		})
	case ConnectionsAlert:
		text := "Au-delà, elle refuse les suivantes."
		if !a.Pooled {
			text += " PgBouncer, dans les réglages de cette application, les partage entre vos applications."
		}
		return fmt.Sprintf("La base %s a %d connexions sur %d", a.App, a.Used, a.Limit), text
	}
	return string(a.Kind), a.Error
}

// before adds a word to what may be missing.
func before(word, what string) string {
	if what == "" {
		return ""
	}
	return word + what
}

// points tells the serious points of the security, in the words of their kinds.
func (a AlertData) points(words map[PointKind]string) string {
	var out []string
	for point := range strings.SplitSeq(a.Points, ", ") {
		kind, subject, _ := strings.Cut(point, " ")
		text := words[PointKind(kind)]
		if strings.Contains(text, "%s") {
			text = fmt.Sprintf(text, subject)
		}
		out = append(out, cmp.Or(text, point+"."))
	}
	return strings.Join(out, " ")
}
