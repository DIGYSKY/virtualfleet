import { useLocation, useRouterState } from "@tanstack/react-router";
import { useEffect } from "react";

declare module "@tanstack/react-router" {
  interface HistoryState {
    /** What to show on the page that opens: the `data-spot` of a field, a line or a card. */
    spot?: string;
  }
}

/** What the search has just sent the person to, for a page that would not show it by itself. */
export const useAskedSpot = () => useLocation({ select: (l) => l.state.spot });

/** Brings what was asked for into view, once the page has it, and lights it for a moment. */
export function useSpotlight() {
  // The other location already changes while the last page is still there.
  const spot = useRouterState({ select: (s) => s.resolvedLocation?.state.spot });
  const visit = useRouterState({ select: (s) => s.resolvedLocation?.state.__TSR_key });
  // biome-ignore lint/correctness/useExhaustiveDependencies: the same spot can be asked for again
  useEffect(() => (spot ? waitFor(spot) : undefined), [spot, visit]);
}

/** The page may still be loading. Nobody is moved any more once they have done something. */
function waitFor(spot: string) {
  const selector = `#content [data-spot="${CSS.escape(spot)}"]`;
  const gestures = ["pointerdown", "keydown", "wheel"] as const;
  const look = () => {
    const found = document.querySelector<HTMLElement>(selector);
    if (!found) return;
    stop();
    show(found);
  };
  const watch = new MutationObserver(look);
  const frame = requestAnimationFrame(() => {
    watch.observe(document.body, { childList: true, subtree: true });
    for (const g of gestures) addEventListener(g, stop, { capture: true });
    look();
  });
  const timer = setTimeout(stop, 10_000);
  function stop() {
    cancelAnimationFrame(frame);
    clearTimeout(timer);
    watch.disconnect();
    for (const g of gestures) removeEventListener(g, stop, { capture: true });
  }
  return stop;
}

const controls = "input:not([aria-hidden]),textarea,button,[role=checkbox],[role=combobox]";

/** Puts out what is still lit. */
let dim = () => {};

function show(found: HTMLElement) {
  found.scrollIntoView({ block: found.offsetHeight > innerHeight / 2 ? "start" : "center" });
  dim();
  found.dataset.lit = "";
  const timer = setTimeout(() => dim(), 2500);
  dim = () => {
    clearTimeout(timer);
    delete found.dataset.lit;
  };
  // The field itself is ready to be changed, but no keyboard comes up on a phone.
  if ("control" in found.dataset && !matchMedia("(pointer: coarse)").matches) {
    const control = found.querySelector<HTMLElement>(controls);
    control?.focus({ preventScroll: true });
    if (control && control === document.activeElement) return;
  }
  if (!found.hasAttribute("tabindex")) {
    found.tabIndex = -1;
    found.addEventListener("blur", () => found.removeAttribute("tabindex"), { once: true });
  }
  found.focus({ preventScroll: true });
}
