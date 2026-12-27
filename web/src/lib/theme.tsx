import { createContext, type ReactNode, useContext, useEffect, useMemo, useState } from "react";

export type ThemeChoice = "light" | "dark" | "system";

const storageKey = "virtualfleet.theme";
const darkQuery = "(prefers-color-scheme: dark)";

function stored(): ThemeChoice {
  try {
    const value = localStorage.getItem(storageKey);
    return value === "light" || value === "dark" ? value : "system";
  } catch {
    return "system"; // storage may be blocked
  }
}

const ThemeContext = createContext<{ choice: ThemeChoice; choose: (c: ThemeChoice) => void } | null>(null);

/** Applies the theme to the page and remembers the choice in this browser. */
export function ThemeProvider({ children, forced }: { children: ReactNode; forced?: "light" | "dark" }) {
  const [choice, setChoice] = useState<ThemeChoice>(() => forced ?? stored());

  useEffect(() => {
    const media = matchMedia(darkQuery);
    const apply = () => {
      const dark = choice === "dark" || (choice === "system" && media.matches);
      document.documentElement.dataset.theme = dark ? "dark" : "light";
    };
    apply();
    media.addEventListener("change", apply);
    return () => media.removeEventListener("change", apply);
  }, [choice]);

  const value = useMemo(
    () => ({
      choice,
      choose: (next: ThemeChoice) => {
        setChoice(next);
        if (forced) return;
        try {
          if (next === "system") localStorage.removeItem(storageKey);
          else localStorage.setItem(storageKey, next);
        } catch {
          // The choice then lasts until the page is closed.
        }
      },
    }),
    [choice, forced],
  );
  return <ThemeContext value={value}>{children}</ThemeContext>;
}

export function useTheme() {
  const value = useContext(ThemeContext);
  if (!value) throw new Error("useTheme needs a ThemeProvider");
  return value;
}
