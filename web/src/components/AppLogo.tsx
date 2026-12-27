import clsx from "clsx";
import { useState } from "react";

export type AppLogoProps = {
  /** The name of a file of `public/logos`: nothing is asked elsewhere. */
  file?: string;
  /** Always written next to it: the logo says nothing more. */
  title: string;
  size?: "sm" | "md";
};

/** The logo of an app or of a system, or its first letter when there is none. */
export function AppLogo({ file, title, size = "md" }: AppLogoProps) {
  const [broken, setBroken] = useState<string>();
  const box = size === "sm" ? "size-6 rounded-sm p-0.5" : "size-10 rounded-md p-1";
  if (!file || broken === file)
    return (
      <span
        aria-hidden
        className={clsx("grid flex-none place-items-center bg-accent-soft font-semibold text-accent", box)}
      >
        {title.trim().charAt(0).toUpperCase()}
      </span>
    );
  // Many logos are dark, on nothing: they need a light ground in both themes.
  return (
    <span aria-hidden className={clsx("flex-none bg-[white]", box)}>
      <img
        src={`/logos/${encodeURIComponent(file)}`}
        alt=""
        loading="lazy"
        decoding="async"
        onError={() => setBroken(file)}
        className="size-full object-contain"
      />
    </span>
  );
}

const systems = ["debian", "ubuntu", "fedora", "almalinux", "rocky", "alpine", "arch", "opensuse", "centos"];

/** The logo of the system of an image of VM, such as debian-13. */
export function systemLogo(image: string) {
  const system = systems.find((name) => image.startsWith(`${name}-`));
  return system && `os-${system}.svg`;
}
