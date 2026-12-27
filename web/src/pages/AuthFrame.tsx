import { Languages } from "lucide-react";
import { type ReactNode, useEffect } from "react";
import { useLocale } from "@/app/locale";
import { Button } from "@/components/Button";
import { Logo } from "@/components/Logo";
import { ThemeSwitch } from "@/components/ThemeSwitch";
import { useI18n } from "@/i18n/i18n";

/** The pages that stand alone: login, first visit, invitation. */
export function AuthFrame({
  title,
  step,
  hint,
  children,
}: {
  title: string;
  step?: string;
  hint?: ReactNode;
  children: ReactNode;
}) {
  const { t } = useI18n();
  const { locale, choose } = useLocale();
  const other = locale === "fr" ? "en" : "fr";
  useEffect(() => {
    document.title = `${title} · VirtualFleet`;
  }, [title]);
  return (
    <div className="flex min-h-dvh flex-col items-center justify-center gap-6 px-5 py-10">
      <Logo size={32} />
      <main className="w-full max-w-110 rounded-lg border border-line bg-surface p-7">
        {step && <p className="m-0 mb-1 text-muted text-sm">{step}</p>}
        <h1 className="heading m-0 break-words text-xl">{title}</h1>
        {hint && <p className="m-0 mt-1.5 text-muted">{hint}</p>}
        <div className="mt-4.5">{children}</div>
      </main>
      <div className="flex flex-wrap items-center justify-center gap-2">
        <ThemeSwitch />
        <Button
          variant="quiet"
          lang={other}
          icon={<Languages aria-hidden size={16} />}
          onClick={() => choose(other)}
        >
          {t.language[other]}
        </Button>
      </div>
    </div>
  );
}
