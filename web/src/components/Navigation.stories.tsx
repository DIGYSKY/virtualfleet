import type { Meta, StoryObj } from "@storybook/react-vite";
import { HardDrive, Network, Server } from "lucide-react";
import { expect, screen, userEvent, waitFor } from "storybook/test";
import type { MenuAction } from "./Menu";
import { Breadcrumbs, NavTabs, Tabs } from "./Navigation";
import { ResourceTree } from "./ResourceTree";
import { type InstanceState, StateIcon } from "./State";
import { TaskLog } from "./TaskLog";

const meta = { title: "Navigation/Structure" } satisfies Meta;
export default meta;
type Story = StoryObj;

export const Onglets: Story = {
  render: () => (
    <div className="flex flex-col gap-6">
      <Breadcrumbs
        items={[
          { label: "noeud-1", href: "#noeud" },
          { label: "default", href: "#groupe" },
          { label: "sauvegarde" },
        ]}
      />
      <NavTabs
        label="Rubriques du nœud"
        tabs={[
          { label: "Résumé", href: "#resume" },
          { label: "Instances", href: "#instances", current: true },
          { label: "Stockage", href: "#stockage" },
          { label: "Réseaux", href: "#reseaux" },
        ]}
      />
      <Tabs
        label="Rubriques de la fiche"
        tabs={[
          { value: "overview", label: "Vue d'ensemble", content: "Contenu de la vue d'ensemble." },
          { value: "logs", label: "Journaux", content: "Contenu des journaux." },
        ]}
      />
    </div>
  ),
  play: async ({ canvas }) => {
    canvas.getByRole("tab", { name: "Vue d'ensemble" }).focus();
    await userEvent.keyboard("{ArrowRight}{Enter}");
    await expect(canvas.getByRole("tab", { name: "Journaux" })).toHaveAttribute("aria-selected", "true");
    await expect(await canvas.findByRole("tabpanel", { name: "Journaux" })).toHaveTextContent(
      "Contenu des journaux.",
    );
  },
};

const actions: MenuAction[] = [
  { label: "Arrêter", onSelect: () => {} },
  { label: "Redémarrer", onSelect: () => {} },
  { label: "Supprimer", onSelect: () => {}, danger: true },
];
const instance = (name: string, state: InstanceState, external = false) => ({
  id: name,
  name,
  href: `#${name}`,
  icon: <StateIcon state={state} />,
  actions: external ? undefined : actions,
});

export const Arbre: Story = {
  render: () => (
    <div className="w-64 rounded-lg border border-line bg-surface p-2">
      <ResourceTree
        current="#sauvegarde"
        label="Contenu : Instances"
        branches={[
          {
            id: "all",
            name: "Toutes les instances",
            href: "#toutes",
            icon: <Server aria-hidden size={16} />,
            count: 6,
          },
          {
            id: "default",
            name: "default",
            href: "#default",
            count: 2,
            items: [instance("sauvegarde", "failed"), instance("tableur", "stopped")],
          },
          {
            id: "maison",
            name: "maison",
            href: "#maison",
            count: 1,
            items: [
              {
                ...instance("domotique", "running"),
                children: [
                  { ...instance("mqtt", "running"), kind: "conteneur" },
                  { ...instance("vm-essai", "stopped"), kind: "VM" },
                ],
              },
            ],
          },
          {
            id: "external",
            name: "Externes",
            href: "#externes",
            count: 1,
            items: [instance("media", "running", true)],
          },
          {
            id: "storage",
            name: "Stockage",
            href: "#stockage",
            items: [{ id: "nvme", name: "nvme", href: "#nvme", icon: <HardDrive aria-hidden size={13} /> }],
          },
          {
            id: "networks",
            name: "Réseaux",
            href: "#reseaux",
            items: [
              { id: "default", name: "default", href: "#net", icon: <Network aria-hidden size={13} /> },
            ],
          },
        ]}
      />
    </div>
  ),
  play: async ({ canvas }) => {
    const fold = canvas.getByRole("button", { name: "Replier maison" });
    await userEvent.click(fold);
    await expect(canvas.queryByText("domotique")).not.toBeInTheDocument();
    // The focus must survive the change, or keyboard users would start over.
    await expect(canvas.getByRole("button", { name: "Déplier maison" })).toHaveFocus();
    await userEvent.keyboard("{Enter}");
    await expect(canvas.getByText("mqtt")).toBeVisible();

    await expect(canvas.queryByRole("button", { name: "Actions pour media" })).not.toBeInTheDocument();
    const more = canvas.getByRole("button", { name: "Actions pour sauvegarde" });
    more.focus();
    await userEvent.keyboard("{Enter}");
    await expect(await screen.findByRole("menuitem", { name: "Supprimer" })).toBeVisible();
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(more).toHaveFocus());

    // One stop for Tab, then the arrows.
    const link = canvas.getByRole("link", { name: "En échec sauvegarde" });
    await userEvent.keyboard("{ArrowLeft}");
    await expect(link).toHaveFocus();
    await userEvent.keyboard("{ArrowDown}");
    await expect(canvas.getByRole("link", { name: "Arrêtée tableur" })).toHaveFocus();
    await userEvent.keyboard("{ArrowLeft}");
    await expect(canvas.getByRole("link", { name: "default 2" })).toHaveFocus();
    await userEvent.keyboard("{ArrowLeft}{ArrowDown}");
    await expect(canvas.getByRole("link", { name: "maison 1" })).toHaveFocus();
    const stops = [...canvas.getByRole("navigation").querySelectorAll("ul a, ul button")].filter(
      (x) => (x as HTMLElement).tabIndex === 0,
    );
    await expect(stops).toEqual([document.activeElement]);

    await userEvent.type(canvas.getByRole("searchbox"), "mqtt");
    await expect(canvas.getByRole("link", { name: "En marche mqtt conteneur" })).toBeVisible();
    await expect(canvas.queryByRole("link", { name: "default 2" })).not.toBeInTheDocument();
  },
};

export const Journal: Story = {
  name: "Journal des tâches",
  render: () => (
    <TaskLog
      tasks={[
        {
          id: "4",
          start: "16:02",
          duration: "en cours",
          target: "essai-ubuntu",
          action: "Démarrage",
          by: "camille",
          status: "running",
        },
        {
          id: "3",
          start: "14:58",
          duration: "4 s",
          target: "web-replica-0",
          action: "Création du réplica",
          by: "autoscaling",
          status: "succeeded",
        },
        {
          id: "1",
          start: "02:00",
          duration: "1 h 12",
          target: "sauvegarde",
          action: "Exécution planifiée",
          by: "planificateur",
          status: "failed",
          detail: "mémoire insuffisante",
        },
      ]}
    />
  ),
};
