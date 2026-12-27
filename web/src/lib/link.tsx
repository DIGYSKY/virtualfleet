import { type ComponentProps, type ComponentType, createContext, useContext } from "react";

export type LinkProps = Omit<ComponentProps<"a">, "href"> & { href: string };

function PlainLink(props: LinkProps) {
  return <a {...props} />;
}

/** The application gives its router's link here. Components stay free of any router. */
export const LinkContext = createContext<ComponentType<LinkProps>>(PlainLink);

export function Link(props: LinkProps) {
  const Component = useContext(LinkContext);
  return <Component {...props} />;
}
