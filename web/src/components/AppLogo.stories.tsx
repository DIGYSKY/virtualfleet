import type { Meta, StoryObj } from "@storybook/react-vite";
import { AppLogo } from "./AppLogo";

const meta = { title: "Données/Logo d'application" } satisfies Meta;
export default meta;

/** Toujours à côté du nom, qui est écrit. Sans logo, l'initiale le remplace. */
export const Logos: StoryObj = {
  render: () => (
    <ul className="m-0 grid list-none gap-3 p-0">
      {(
        [
          ["Nextcloud", "nextcloud.svg", "md"],
          ["Sans logo", undefined, "md"],
          ["Debian 13", "os-debian.svg", "sm"],
        ] as const
      ).map(([title, file, size]) => (
        <li key={title} className="flex items-center gap-3">
          <AppLogo file={file} title={title} size={size} />
          {title}
        </li>
      ))}
    </ul>
  ),
};
