import type { Meta, StoryObj } from "@storybook/react-vite";
import { useMemo } from "react";
import { expect, fn, waitFor } from "storybook/test";
import type { Channel } from "@/app/console";
import Terminal from "./Terminal";

const send = fn();
const greeting = [
  "\u001b[1;32mroot@web\u001b[0m:\u001b[1;34m/etc/nginx\u001b[0m# ls",
  "\u001b[1;34mconf.d\u001b[0m  fastcgi_params  mime.types  nginx.conf",
  "\u001b[1;32mroot@web\u001b[0m:\u001b[1;34m/etc/nginx\u001b[0m# ",
].join("\r\n");

const meta = {
  title: "Données/Terminal",
  component: Terminal,
  parameters: {
    docs: {
      description: {
        component:
          "Le terminal d'un conteneur, ou la console série d'une VM. Sombre dans les deux thèmes. Il garde toutes les touches : Ctrl + Alt + Maj rend le clavier à la page.",
      },
    },
  },
} satisfies Meta<typeof Terminal>;
export default meta;

function Example({ size }: { size?: { columns: number; rows: number } }) {
  const channel = useMemo<Channel>(
    () => ({
      open: (show) => show(new TextEncoder().encode(greeting)),
      send: (data) => send(new TextDecoder().decode(data)),
      resize: () => {},
      active: () => {},
    }),
    [],
  );
  return (
    <div className="h-120 rounded-md bg-terminal p-2">
      <Terminal
        label="Terminal dans web"
        channel={channel}
        size={size}
        onReady={() => {}}
        onRelease={() => {}}
      />
    </div>
  );
}

type Story = StoryObj<typeof Example>;

export const Remplit: Story = {
  render: () => <Example />,
  play: async ({ canvas, userEvent }) => {
    const field = await canvas.findByRole("textbox", { name: "Terminal dans web" });
    field.focus();
    await userEvent.keyboard("ls");
    await waitFor(() => expect(send.mock.calls.flat().join("")).toContain("ls"));
  },
};

export const TailleFixe: Story = { render: () => <Example size={{ columns: 80, rows: 24 }} /> };
