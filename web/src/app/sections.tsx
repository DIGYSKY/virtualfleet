import {
  Activity,
  Bell,
  Bot,
  Box,
  Boxes,
  BrickWall,
  CalendarClock,
  DatabaseBackup,
  FileCode,
  FolderGit2,
  Globe,
  HardDrive,
  House,
  KeyRound,
  LayoutGrid,
  type LucideIcon,
  Network,
  RefreshCw,
  Server,
  Settings,
  Share2,
  ShieldCheck,
  SlidersHorizontal,
  Store,
  Users,
  Vault,
  Waypoints,
} from "lucide-react";
import type { Role } from "@/api/client";
import type { Messages } from "@/i18n/i18n";

export type SectionId = "home" | "instances" | "apps" | "network" | "data" | "watch" | "settings";

/** A page of a section, and what its address begins with once something is open in it. */
export type SectionPage = { href: string; label: string; icon: LucideIcon; under?: string; need?: Role };
export type Section = { id: SectionId; label: string; icon: LucideIcon; pages: readonly SectionPage[] };

/** Where every page of the node is, for the sections, the tree, the phone and the search. */
export function sectionsOf(t: Messages): Section[] {
  return [
    { id: "home", label: t.nav.home, icon: House, pages: [{ href: "/", label: t.nav.home, icon: House }] },
    {
      id: "instances",
      label: t.nav.instances,
      icon: Server,
      pages: [
        { href: "/instances", label: t.nav.instances, icon: Server },
        { href: "/groups", label: t.groups.title, icon: Boxes },
      ],
    },
    {
      id: "apps",
      label: t.nav.apps,
      icon: LayoutGrid,
      pages: [
        { href: "/projects", label: t.projects.title, icon: FolderGit2, under: "/apps" },
        { href: "/catalog", label: t.catalog.title, icon: Store },
      ],
    },
    {
      id: "network",
      label: t.nav.network,
      icon: Network,
      pages: [
        { href: "/traffic", label: t.traffic.title, icon: Waypoints },
        { href: "/domains", label: t.domains.title, icon: Globe },
        { href: "/networks", label: t.nav.networks, icon: Network },
        { href: "/firewall", label: t.firewall.title, icon: BrickWall, need: "admin" },
      ],
    },
    {
      id: "data",
      label: t.nav.data,
      icon: HardDrive,
      pages: [
        { href: "/storage", label: t.storage.full, icon: HardDrive },
        { href: "/backups", label: t.backups.title, icon: DatabaseBackup },
      ],
    },
    {
      id: "watch",
      label: t.nav.watch,
      icon: Activity,
      pages: [
        { href: "/alerts", label: t.alerts.title, icon: Bell },
        { href: "/approvals", label: t.agents.title, icon: Bot, need: "admin" },
        { href: "/security", label: t.security.title, icon: ShieldCheck, need: "admin" },
        { href: "/activity", label: t.activity.title, icon: Activity },
        { href: "/routines", label: t.routines.title, icon: CalendarClock },
      ],
    },
    {
      id: "settings",
      label: t.settings.title,
      icon: SlidersHorizontal,
      pages: [
        { href: "/settings", label: t.accounts.general, icon: Settings },
        { href: "/settings/notifications", label: t.channels.title, icon: Bell },
        { href: "/settings/accounts", label: t.accounts.title, icon: Users },
        { href: "/settings/tokens", label: t.tokens.title, icon: KeyRound },
        { href: "/settings/secrets", label: t.secrets.title, icon: Vault },
        { href: "/settings/scripts", label: t.library.title, icon: FileCode },
        { href: "/settings/sharing", label: t.sharing.title, icon: Share2 },
        { href: "/settings/updates", label: t.updates.title, icon: RefreshCw },
      ],
    },
  ];
}

const within = (pathname: string, base: string | undefined) =>
  !!base && (pathname === base || (base !== "/" && pathname.startsWith(`${base}/`)));

/** The section of an address. None for the account or a report. */
export const sectionAt = (sections: readonly Section[], pathname: string) =>
  sections.find((s) => s.pages.some((p) => within(pathname, p.href) || within(pathname, p.under)));

/** The icon of what a section lists. */
export const itemIcons = {
  app: Box,
  entrypoint: Waypoints,
  domain: Globe,
  network: Network,
  pool: HardDrive,
  routine: CalendarClock,
};
