/** The first round number above a value: 1, 2, 5, 10… of its unit. */
export function niceTop(value: number, base: 1000 | 1024 = 1000) {
  if (!(value > 0)) return 1;
  const unit = base ** Math.floor(Math.log(value) / Math.log(base));
  const step = [1, 2, 5, 10, 20, 50, 100, 200, 500].find((n) => n * unit >= value);
  return (step ?? base) * unit;
}
