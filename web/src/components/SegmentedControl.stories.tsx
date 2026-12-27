import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, userEvent } from "storybook/test";
import { SegmentedControl } from "./SegmentedControl";
import { ThemeSwitch } from "./ThemeSwitch";

const meta = { title: "Saisie/Choix direct" } satisfies Meta;
export default meta;
type Story = StoryObj;

export const Mode: Story = {
  render: function Render() {
    const [value, setValue] = useState<"standard" | "advanced">("standard");
    return (
      <SegmentedControl
        label="Niveau de réglage"
        value={value}
        onValueChange={setValue}
        segments={[
          { value: "standard", label: "Standard" },
          { value: "advanced", label: "Avancé" },
        ]}
      />
    );
  },
  play: async ({ canvas }) => {
    const advanced = canvas.getByRole("button", { name: "Avancé" });
    await userEvent.click(advanced);
    await expect(advanced).toHaveAttribute("aria-pressed", "true");
    // One segment always stays chosen.
    await userEvent.click(advanced);
    await expect(advanced).toHaveAttribute("aria-pressed", "true");
  },
};

export const Filtres: Story = {
  render: function Render() {
    const [value, setValue] = useState("all");
    return (
      <SegmentedControl
        look="separate"
        label="Filtrer les instances"
        value={value}
        onValueChange={setValue}
        segments={[
          { value: "all", label: "Toutes", count: 14 },
          { value: "running", label: "En marche", count: 10 },
          { value: "stopped", label: "Arrêtées", count: 2 },
          { value: "todo", label: "À traiter", count: 2 },
          { value: "external", label: "Externes", count: 3 },
        ]}
      />
    );
  },
};

export const Theme: Story = {
  name: "Thème",
  render: () => <ThemeSwitch />,
  play: async ({ canvas }) => {
    const before = document.documentElement.dataset.theme;
    await userEvent.click(canvas.getByRole("button", { name: "Thème sombre" }));
    await expect(document.documentElement).toHaveAttribute("data-theme", "dark");
    await userEvent.click(
      canvas.getByRole("button", { name: before === "dark" ? "Thème sombre" : "Thème clair" }),
    );
    await expect(document.documentElement).toHaveAttribute("data-theme", before);
  },
};
