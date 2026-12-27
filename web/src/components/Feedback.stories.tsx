import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, fn, screen, userEvent, waitFor } from "storybook/test";
import { Button } from "./Button";
import { Card } from "./Card";
import { ConfirmDialog, Dialog } from "./Dialog";
import { EmptyState, Notice, Skeleton } from "./Notice";
import { SegmentedControl } from "./SegmentedControl";
import { useToast } from "./Toast";

const meta = { title: "Retours/Messages et fenêtres" } satisfies Meta;
export default meta;
type Story = StoryObj;

export const Bandeaux: Story = {
  render: () => (
    <div className="flex flex-col gap-3">
      <Notice
        tone="danger"
        title="Arrêtée à 03:12 : la mémoire a manqué"
        actions={<Button variant="primary">Passer à 1 Go et redémarrer</Button>}
      >
        Le conteneur a atteint sa limite de 512 Mo et le système l'a arrêté (code 137).
      </Notice>
      <Notice tone="warning" title="Docker ne répond pas">
        La liste est incomplète : les conteneurs n'apparaissent pas.
      </Notice>
      <Notice title="Connexion perdue, nouvelle tentative en cours">
        Les données affichées datent de 14:32.
      </Notice>
    </div>
  ),
};

export const Vide: Story = {
  render: () => (
    <Card>
      <EmptyState title="Aucune instance ne correspond" action={<Button>Effacer la recherche</Button>}>
        Essayez un autre nom, ou affichez toutes les instances.
      </EmptyState>
    </Card>
  ),
};

export const Chargement: Story = {
  render: () => (
    <Card title="Instances" className="max-w-160">
      <Skeleton lines={5} />
    </Card>
  ),
};

/** Une réussite disparaît seule. Un échec reste jusqu'à ce qu'on le ferme. */
export const Notifications: Story = {
  render: function Render() {
    const toast = useToast();
    return (
      <div className="flex gap-2">
        <Button onClick={() => toast.success("web est en marche")}>Réussite</Button>
        <Button
          onClick={() => toast.failure("essai-ubuntu n'a pas démarré", "Le réseau default n'est pas actif.")}
        >
          Échec
        </Button>
      </div>
    );
  },
  play: async ({ canvas }) => {
    await userEvent.click(canvas.getByRole("button", { name: "Réussite" }));
    await userEvent.click(canvas.getByRole("button", { name: "Échec" }));
    await expect((await screen.findAllByText("Le réseau default n'est pas actif.")).length).toBeGreaterThan(
      0,
    );
  },
};

const confirmed = fn();

/** Pour une perte définitive, il faut saisir le nom. Échap et « Annuler » ferment sans rien faire. */
export const Suppression: Story = {
  render: function Render() {
    const [open, setOpen] = useState(false);
    return (
      <>
        <Button variant="danger" onClick={() => setOpen(true)}>
          Supprimer
        </Button>
        <ConfirmDialog
          open={open}
          onOpenChange={setOpen}
          title="Supprimer sauvegarde ?"
          action="Supprimer"
          danger
          typeName="sauvegarde"
          onConfirm={() => {
            confirmed();
            setOpen(false);
          }}
        >
          Le conteneur et son volume « sauvegardes » seront effacés. Cette action est définitive.
        </ConfirmDialog>
      </>
    );
  },
  play: async ({ canvas }) => {
    confirmed.mockClear();
    const trigger = canvas.getByRole("button", { name: "Supprimer" });
    await userEvent.click(trigger);
    const dialog = await screen.findByRole("alertdialog", { name: "Supprimer sauvegarde ?" });
    const input = screen.getByLabelText(/saisissez « sauvegarde »/);
    await userEvent.type(input, "sauvegard{Enter}");
    await expect(confirmed).not.toHaveBeenCalled();
    await userEvent.type(input, "e{Enter}");
    await expect(confirmed).toHaveBeenCalledOnce();
    await waitFor(() => expect(dialog).not.toBeInTheDocument());
    await waitFor(() => expect(trigger).toHaveFocus());
    await userEvent.click(trigger); // open again, so that its contrasts are checked too
    await expect(await screen.findByLabelText(/saisissez « sauvegarde »/)).toHaveValue("");
  },
};

/** La création prend 90 % de l'écran sur ordinateur, tout l'écran sur téléphone. */
export const Creation: Story = {
  name: "Fenêtre de création",
  parameters: { docs: { story: { inline: false, iframeHeight: 640 } } },
  render: function Render() {
    const [open, setOpen] = useState(false);
    const [mode, setMode] = useState("standard");
    return (
      <>
        <Button variant="primary" onClick={() => setOpen(true)}>
          Créer une VM
        </Button>
        <Dialog
          open={open}
          onOpenChange={setOpen}
          size="workspace"
          title="Créer une VM"
          toolbar={
            <SegmentedControl
              label="Niveau de réglage"
              value={mode}
              onValueChange={setMode}
              segments={[
                { value: "standard", label: "Standard" },
                { value: "advanced", label: "Avancé" },
              ]}
            />
          }
          footer={
            <>
              <Button onClick={() => setOpen(false)}>Annuler</Button>
              <Button variant="primary">Créer la VM</Button>
            </>
          }
        >
          <Card title="Identité">Les sections du formulaire se placent ici.</Card>
        </Dialog>
      </>
    );
  },
  play: async ({ canvas }) => {
    await userEvent.click(canvas.getByRole("button", { name: "Créer une VM" }));
    const dialog = await screen.findByRole("dialog", { name: "Créer une VM" });
    await waitFor(() => expect(dialog).toBeVisible()); // it fades in
  },
};
