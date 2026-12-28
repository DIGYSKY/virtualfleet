import type { Preview } from "@storybook/react-vite";
import { useEffect } from "react";
import { configure } from "storybook/test";
import { ToastProvider } from "@/components/Toast";
import { I18nProvider, type Locale } from "@/i18n/i18n";
import { ThemeProvider } from "@/lib/theme";
import "@/styles/index.css";

// On a busy machine, a window can take more than the usual second to fade in.
configure({ asyncUtilTimeout: 5000 });

export default {
  tags: ["autodocs"],
  parameters: {
    layout: "padded",
    a11y: {
      test: "error",
      // See src/test/accessible.ts.
      context: { exclude: ["[data-base-ui-focus-guard]"] },
      options: { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"] },
    },
    controls: { expanded: true },
    options: { storySort: { order: ["Règles", "Base", "Saisie", "Données", "Retours", "Navigation"] } },
  },
  globalTypes: {
    theme: {
      description: "Thème",
      toolbar: {
        icon: "mirror",
        items: [
          { value: "light", title: "Clair" },
          { value: "dark", title: "Sombre" },
        ],
        dynamicTitle: true,
      },
    },
    locale: {
      description: "Langue",
      toolbar: {
        icon: "globe",
        items: [
          { value: "fr", title: "Français" },
          { value: "en", title: "English" },
        ],
        dynamicTitle: true,
      },
    },
  },
  initialGlobals: { theme: import.meta.env.VITE_STORY_THEME ?? "light", locale: "fr" },
  decorators: [
    (Story, { globals }) => {
      useEffect(() => {
        document.documentElement.lang = globals.locale;
      }, [globals.locale]);
      return (
        <I18nProvider locale={globals.locale as Locale}>
          <ThemeProvider key={globals.theme} forced={globals.theme}>
            <ToastProvider>
              <Story />
            </ToastProvider>
          </ThemeProvider>
        </I18nProvider>
      );
    },
  ],
} satisfies Preview;
