import { createContext, type ReactNode, useContext, useEffect, useMemo, useState } from "react";
import { I18nProvider, type Locale } from "@/i18n/i18n";

const storageKey = "virtualfleet.locale";

function initial(): Locale {
  try {
    const kept = localStorage.getItem(storageKey);
    if (kept === "fr" || kept === "en") return kept;
  } catch {
    // storage may be blocked
  }
  return navigator.language.toLowerCase().startsWith("fr") ? "fr" : "en";
}

const LocaleContext = createContext<{ locale: Locale; choose: (l: Locale) => void } | null>(null);

/** The language of the browser, unless another one was chosen here. */
export function LocaleProvider({ children }: { children: ReactNode }) {
  const [locale, setLocale] = useState(initial);
  useEffect(() => {
    document.documentElement.lang = locale;
  }, [locale]);
  const value = useMemo(
    () => ({
      locale,
      choose: (next: Locale) => {
        setLocale(next);
        try {
          localStorage.setItem(storageKey, next);
        } catch {
          // The choice then lasts until the page is closed.
        }
      },
    }),
    [locale],
  );
  return (
    <LocaleContext value={value}>
      <I18nProvider locale={locale}>{children}</I18nProvider>
    </LocaleContext>
  );
}

export function useLocale() {
  const value = useContext(LocaleContext);
  if (!value) throw new Error("useLocale needs a LocaleProvider");
  return value;
}
