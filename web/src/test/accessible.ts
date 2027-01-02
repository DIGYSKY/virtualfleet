import axe from "axe-core";
import { expect } from "vitest";

/** Fails when the page breaks a rule of WCAG 2.2 AA that a program can check. */
export async function accessible() {
  // A window that fades in has no contrast yet, and it may only start after a frame.
  for (let quiet = 0; quiet < 2; quiet++) {
    await new Promise((done) => requestAnimationFrame(done));
    const ending = document
      .getAnimations()
      .filter(
        (a) =>
          a.playState !== "finished" && a.effect?.getComputedTiming().iterations !== Number.POSITIVE_INFINITY,
      );
    if (ending.length) quiet = -1;
    await Promise.all(ending.map((a) => a.finished.catch(() => undefined)));
  }
  // On a wide screen, the parts of the page scroll, and never the document: its header would go away.
  if (innerWidth >= 1024 && document.querySelectorAll("#content").length === 1) {
    expect(document.documentElement.scrollHeight, "the height of the document").toBeLessThanOrEqual(
      innerHeight,
    );
  }
  // In Safari, Base UI makes buttons of the two empty elements that keep the focus in
  // a window: VoiceOver would not go there otherwise. They need no name.
  const context = { include: document.body, exclude: ["[data-base-ui-focus-guard]"] };
  const { violations } = await axe.run(context, {
    runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"],
  });
  // What the bar at the bottom of a phone half covers can be scrolled: it is measured once in sight.
  const small = violations.find((v) => v.id === "target-size");
  if (small) {
    const [x, y] = [scrollX, scrollY];
    const still: typeof small.nodes = [];
    for (const node of small.nodes) {
      const element = document.querySelector(String(node.target[0]));
      element?.scrollIntoView({ block: "center" });
      const again =
        element && (await axe.run(element, { runOnly: { type: "rule", values: ["target-size"] } }));
      if (!again || again.violations.length) still.push(node);
    }
    scrollTo(x, y);
    small.nodes = still;
    if (!still.length) violations.splice(violations.indexOf(small), 1);
  }
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html).join(" ")}`)).toEqual([]);
}
