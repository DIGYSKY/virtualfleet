import { createContext, type ReactNode, useContext } from "react";
import { en } from "./en";
import { fr } from "./fr";

export type Locale = "fr" | "en";
export type Messages = typeof fr;

const catalogs: Record<Locale, Messages> = { fr, en };
const I18nContext = createContext<{ locale: Locale; t: Messages }>({ locale: "fr", t: fr });

export function I18nProvider({ locale, children }: { locale: Locale; children: ReactNode }) {
  return <I18nContext value={{ locale, t: catalogs[locale] }}>{children}</I18nContext>;
}

export const useI18n = () => useContext(I18nContext);
