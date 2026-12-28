import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, screen, userEvent, waitFor } from "storybook/test";
import {
  CheckboxField,
  FileField,
  PasswordField,
  SearchField,
  SelectField,
  SliderField,
  TextAreaField,
  TextField,
} from "./Field";

const meta = { title: "Saisie/Champs" } satisfies Meta;
export default meta;
type Story = StoryObj;

function TextDemo(props: { initial?: string; error?: string; hint?: string; disabled?: boolean }) {
  const [value, setValue] = useState(props.initial ?? "");
  return (
    <TextField
      className="max-w-80"
      label="Nom"
      mono
      placeholder="essai-web"
      hint={props.hint}
      error={props.error}
      disabled={props.disabled}
      value={value}
      onValueChange={setValue}
    />
  );
}

export const Texte: Story = {
  render: () => <TextDemo initial="essai-web" hint="Lettres minuscules, chiffres et tirets." />,
};

/** L'erreur dit quoi corriger. Elle est liée au champ pour les lecteurs d'écran. */
export const Erreur: Story = {
  render: () => <TextDemo initial="web" error="« web » existe déjà sur ce nœud. Choisissez un autre nom." />,
  play: async ({ canvas }) => {
    const input = canvas.getByLabelText("Nom");
    await expect(input).toBeInvalid();
    await expect(input).toHaveAccessibleDescription(/existe déjà/);
  },
};

export const Desactive: Story = {
  name: "Désactivé",
  render: () => <TextDemo initial="essai-web" disabled />,
};

export const TexteLong: Story = {
  name: "Texte long",
  render: function Render() {
    const [value, setValue] = useState("#cloud-config\npackages:\n  - nginx\n");
    return (
      <TextAreaField
        className="max-w-120"
        label="Configuration cloud-init"
        optional
        mono
        value={value}
        onValueChange={setValue}
      />
    );
  },
};

/** Le contenu est lu dans le navigateur, puis envoyé avec le reste. */
export const Fichier: Story = {
  render: function Render() {
    const [text, setText] = useState("");
    return (
      <FileField
        className="max-w-120"
        label="Certificat"
        accept=".pem,.crt"
        hint={text ? `${text.length} caractères lus` : "Au format PEM."}
        onRead={setText}
      />
    );
  },
  play: async ({ canvas }) => {
    await userEvent.upload(canvas.getByLabelText("Certificat"), new File(["bonjour"], "site.pem"));
    await expect(await canvas.findByText("7 caractères lus")).toBeVisible();
  },
};

const pools = [
  { value: "nvme", label: "nvme, 195 Go libres" },
  { value: "donnees", label: "donnees, 500 Go libres, presque plein" },
  { value: "archive", label: "archive, hors ligne", disabled: true },
];

export const Liste: Story = {
  render: function Render() {
    const [value, setValue] = useState("nvme");
    return (
      <SelectField className="max-w-80" label="Pool" options={pools} value={value} onValueChange={setValue} />
    );
  },
  play: async ({ canvas }) => {
    const trigger = canvas.getByRole("combobox", { name: "Pool" });
    trigger.focus();
    await userEvent.keyboard("{Enter}");
    // The list moves the focus to the chosen option once it is open.
    const chosen = await screen.findByRole("option", { name: /nvme/ });
    await waitFor(() => expect(chosen).toHaveFocus());
    await expect(screen.getByRole("listbox", { name: "Pool" })).toContainElement(chosen);
    await userEvent.keyboard("{ArrowDown}");
    await waitFor(() => expect(screen.getByRole("option", { name: /donnees/ })).toHaveFocus());
    await userEvent.keyboard("{Enter}");
    await waitFor(() => expect(trigger).toHaveTextContent("donnees"));
  },
};

export const Curseur: Story = {
  render: function Render() {
    const [value, setValue] = useState(2);
    return (
      <SliderField
        className="max-w-80"
        label="Mémoire"
        min={0.5}
        max={8}
        step={0.5}
        value={value}
        onValueChange={setValue}
        format={(v) => `${v.toLocaleString("fr-FR")} Go`}
      />
    );
  },
  play: async ({ canvas }) => {
    canvas.getByRole("slider", { name: "Mémoire" }).focus();
    await userEvent.keyboard("{ArrowRight}");
    await expect(canvas.getByRole("slider")).toHaveAttribute("aria-valuetext", "2,5 Go");
  },
};

export const Case: Story = {
  render: function Render() {
    const [on, setOn] = useState(true);
    return (
      <div className="flex flex-col gap-3">
        <CheckboxField
          label="Mémoire ajustable à chaud"
          hint="Le nœud récupère la mémoire inutilisée."
          checked={on}
          onCheckedChange={setOn}
        />
        <CheckboxField
          label="Secure Boot"
          hint="Demande UEFI."
          disabled
          checked={false}
          onCheckedChange={() => {}}
        />
      </div>
    );
  },
  play: async ({ canvas }) => {
    await userEvent.click(canvas.getByText("Mémoire ajustable à chaud"));
    await expect(canvas.getByRole("checkbox", { name: "Mémoire ajustable à chaud" })).not.toBeChecked();
  },
};

export const Recherche: Story = {
  render: function Render() {
    const [value, setValue] = useState("");
    return (
      <SearchField
        className="max-w-100"
        label="Rechercher un nom, une image, un groupe"
        value={value}
        onValueChange={setValue}
      />
    );
  },
};

export const MotDePasse: Story = {
  render: function Render() {
    const [value, setValue] = useState("");
    return <PasswordField className="max-w-80" label="Mot de passe" value={value} onValueChange={setValue} />;
  },
  play: async ({ canvas }) => {
    const field = canvas.getByLabelText("Mot de passe");
    await userEvent.type(field, "cheval correct");
    await expect(field).toHaveAttribute("type", "password");
    await userEvent.click(canvas.getByRole("button", { name: "Afficher le mot de passe" }));
    await expect(field).toHaveAttribute("type", "text");
  },
};
