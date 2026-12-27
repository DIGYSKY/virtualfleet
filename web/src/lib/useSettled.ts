import { useEffect, useState } from "react";

/** A value once it stops changing: what is typed is not worth a question at each key. */
export function useSettled<T>(value: T, pause = 250) {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), pause);
    return () => clearTimeout(timer);
  }, [value, pause]);
  return settled;
}
