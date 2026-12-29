import { useSyncExternalStore } from "react";

// Tailwind's `sm` begins at 40rem.
const media = () => matchMedia("(max-width: 39.99rem)");

/** For what differs in its structure on a phone. What only differs in its look uses `max-sm:`. */
export const usePhone = () =>
  useSyncExternalStore(
    (changed) => {
      const query = media();
      query.addEventListener("change", changed);
      return () => query.removeEventListener("change", changed);
    },
    () => media().matches,
  );
