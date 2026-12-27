import type { Locale } from "@/i18n/i18n";

const units = { fr: ["o", "Ko", "Mo", "Go", "To"], en: ["B", "KB", "MB", "GB", "TB"] };

/** Sizes count in powers of 1024, like the command line. */
export function formatSize(bytes: number, locale: Locale) {
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < 4) {
    value /= 1024;
    unit++;
  }
  const number = new Intl.NumberFormat(locale, { maximumFractionDigits: value < 10 ? 1 : 0 }).format(value);
  return `${number} ${units[locale][unit]}`;
}

const powers = "bkmgt";

/** Reads « 512 Mo », « 1,5 Go », « 512M » or « 0 ». Without a unit, nothing tells what is meant. */
export function parseSize(text: string) {
  const [, number = "", unit = ""] =
    /^(\d+(?:[.,]\d+)?)\s*(o|b|[kmgt](?:i?[ob])?)?$/i.exec(text.trim()) ?? [];
  if (!number) return undefined;
  const count = Number(number.replace(",", "."));
  if (!unit) return count === 0 ? 0 : undefined;
  return Math.round(count * 1024 ** powers.indexOf(unit.toLowerCase().replace(/^o/, "b").charAt(0)));
}

/** Writes a size in full, as the command line takes it: 1536M. */
export function writeSize(bytes: number) {
  let value = bytes;
  let power = 0;
  while (value && value % 1024 === 0 && power < 4) {
    value /= 1024;
    power++;
  }
  return `${value}${power ? powers.charAt(power).toUpperCase() : bytes ? "B" : ""}`;
}

export const formatNumber = (value: number, locale: Locale) =>
  new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(value);

/** The hour, with the day unless it is today. */
export function formatMoment(iso: string, locale: Locale, now = new Date()) {
  const date = new Date(iso);
  const today = date.toDateString() === now.toDateString();
  return new Intl.DateTimeFormat(locale, {
    ...(!today && { day: "numeric", month: "short" }),
    ...(date.getFullYear() !== now.getFullYear() && { year: "numeric" }),
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

/** The same moment, inside a sentence. */
export function formatAt(iso: string, locale: Locale, now = new Date()) {
  const date = new Date(iso);
  const hour = date.toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit" });
  if (date.toDateString() === now.toDateString()) return locale === "fr" ? `à ${hour}` : `at ${hour}`;
  const day = new Intl.DateTimeFormat(locale, {
    day: "numeric",
    month: "short",
    ...(date.getFullYear() !== now.getFullYear() && { year: "numeric" }),
  }).format(date);
  return locale === "fr" ? `le ${day} à ${hour}` : `on ${day} at ${hour}`;
}

/** How many per second: a decimal only for small numbers. */
export const formatRate = (value: number, locale: Locale) =>
  new Intl.NumberFormat(locale, { maximumFractionDigits: value < 10 ? 1 : 0 }).format(value);

/** A day, with its year unless it is this one. */
export function formatDay(iso: string, locale: Locale, now = new Date()) {
  const date = new Date(iso);
  return new Intl.DateTimeFormat(locale, {
    day: "numeric",
    month: "long",
    ...(date.getFullYear() !== now.getFullYear() && { year: "numeric" }),
  }).format(date);
}

export const formatPercent = (value: number, locale: Locale) =>
  `${new Intl.NumberFormat(locale, { maximumFractionDigits: value > 0 && value < 1 ? 1 : 0 }).format(value)} %`;

/** Network speeds are given in bits, like those of the links. */
export function formatBits(bytesPerSecond: number, locale: Locale) {
  let value = bytesPerSecond * 8;
  let unit = 0;
  while (value >= 1000 && unit < 3) {
    value /= 1000;
    unit++;
  }
  const number = new Intl.NumberFormat(locale, { maximumFractionDigits: value < 10 ? 1 : 0 }).format(value);
  return `${number} ${["bit/s", "kbit/s", "Mbit/s", "Gbit/s"][unit]}`;
}

/** To the second, for logs. */
export const formatClock = (iso: string, locale: Locale) =>
  new Date(iso).toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit", second: "2-digit" });

export function formatDuration(from: string, to: string) {
  return formatSeconds(Math.max(0, Math.round((Date.parse(to) - Date.parse(from)) / 1000)));
}

export function formatSeconds(seconds: number) {
  if (seconds < 60) return `${seconds} s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes} min ${String(seconds % 60).padStart(2, "0")}`;
  return `${Math.floor(minutes / 60)} h ${String(minutes % 60).padStart(2, "0")}`;
}
