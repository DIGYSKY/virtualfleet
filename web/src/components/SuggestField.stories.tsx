import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, screen, userEvent } from "storybook/test";
import { SuggestField, type Suggestion } from "./SuggestField";

const meta = { title: "Saisie/Suggestions" } satisfies Meta;
export default meta;
type Story = StoryObj;

const items: Suggestion[] = [
  { value: "nginx:", label: "nginx", note: "Official build of Nginx.", tag: "Officielle" },
  { value: "bitnami/nginx:", label: "bitnami/nginx", note: "Bitnami container image for NGINX" },
];

function Demo({ items, status }: { items: Suggestion[]; status?: string }) {
  const [value, setValue] = useState("");
  const [open, setOpen] = useState(false);
  return (
    <SuggestField
      className="max-w-100"
      label="Image"
      value={value}
      onValueChange={setValue}
      open={open}
      onOpenChange={setOpen}
      items={items}
      status={status}
    />
  );
}

export const Images: Story = {
  render: () => <Demo items={items} />,
  play: async ({ canvas }) => {
    await userEvent.type(canvas.getByRole("combobox", { name: "Image" }), "ng");
    await expect(await screen.findByRole("option", { name: /^nginx/ })).toBeVisible();
  },
};

export const SansReponse: Story = {
  render: () => <Demo items={[]} status="La recherche ne répond pas." />,
  play: async ({ canvas }) => {
    await userEvent.type(canvas.getByRole("combobox", { name: "Image" }), "ng");
    await expect(await screen.findByText("La recherche ne répond pas.")).toBeVisible();
  },
};
