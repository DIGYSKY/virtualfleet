import type { Meta, StoryObj } from "@storybook/react-vite";
import { Play, Settings, Trash2 } from "lucide-react";
import { expect, fn, screen, userEvent } from "storybook/test";
import { Button, IconButton } from "./Button";

const meta = {
  title: "Base/Bouton",
  component: Button,
  args: { children: "Démarrer", onClick: fn() },
} satisfies Meta<typeof Button>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Variantes: Story = {
  render: (args) => (
    <div className="flex flex-wrap gap-2">
      <Button {...args} variant="primary">
        Créer une VM
      </Button>
      <Button {...args}>Cloner</Button>
      <Button {...args} variant="danger" icon={<Trash2 aria-hidden size={16} />}>
        Supprimer
      </Button>
      <Button {...args} variant="quiet">
        Tout remettre par défaut
      </Button>
    </div>
  ),
};

export const Petit: Story = { args: { size: "sm", icon: <Play aria-hidden size={14} /> } };

export const Desactive: Story = { name: "Désactivé", args: { disabled: true, variant: "primary" } };

/** Le rôle ne permet pas l'action : elle reste visible, et le survol, le clavier ou le doigt disent pourquoi. */
export const Interdit: Story = {
  args: { denied: "Il faut le rôle Opérateur. Rôle actuel : Lecture seule." },
  play: async ({ canvas, args }) => {
    await userEvent.click(canvas.getByRole("button"));
    await expect(args.onClick).not.toHaveBeenCalled();
    await expect(await screen.findByRole("dialog")).toHaveTextContent("Il faut le rôle Opérateur.");
  },
};

/** Le bouton garde le focus pendant l'action, mais ne réagit plus. */
export const EnCours: Story = {
  args: { busy: true, variant: "primary" },
  play: async ({ canvas, args }) => {
    await userEvent.tab();
    await expect(canvas.getByRole("button")).toHaveFocus();
    await userEvent.keyboard("{Enter}");
    await expect(args.onClick).not.toHaveBeenCalled();
  },
};

export const IconeSeule: Story = {
  name: "Icône seule",
  render: () => (
    <IconButton label="Réglages">
      <Settings aria-hidden size={18} />
    </IconButton>
  ),
};
