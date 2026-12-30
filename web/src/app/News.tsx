import type { ReactNode } from "react";
import { useI18n } from "@/i18n/i18n";

export const repository = "https://github.com/DIGYSKY/virtualfleet";

export function External({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      className="text-accent underline-offset-3 hover:underline"
    >
      {children}
    </a>
  );
}

/** What a version changes. */
export function News({ version }: { version: string }) {
  const { t } = useI18n();
  return <External href={`${repository}/releases/tag/v${version}`}>{t.updates.news}</External>;
}
