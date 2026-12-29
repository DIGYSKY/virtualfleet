import { page } from "vitest/browser";

/** What is not done every day is in the menu of the page. */
export async function fromMenu(name: string) {
  await page.getByRole("button", { name: "Autres actions" }).click();
  return page.getByRole("menuitem", { name: new RegExp(`^${name}`) });
}

/** Opens the window that creates it: « Machine virtuelle », « Conteneur »… */
export async function create(what: string) {
  await page.getByRole("banner").getByRole("button", { name: "Créer", exact: true }).click();
  await page.getByRole("menuitem", { name: new RegExp(`^${what}`) }).click();
}
