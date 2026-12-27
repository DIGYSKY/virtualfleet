/** What this browser remembers of the interface. Storage may be blocked: then nothing is kept. */
export function kept(key: string): string | null {
  try {
    return localStorage.getItem(`virtualfleet.${key}`);
  } catch {
    return null;
  }
}

export function keep(key: string, value: string | null) {
  try {
    if (value === null) localStorage.removeItem(`virtualfleet.${key}`);
    else localStorage.setItem(`virtualfleet.${key}`, value);
  } catch {
    // It lasts until the page is closed.
  }
}
