import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";
import { nodeQuery } from "@/api/queries";

/** Names the tab of the browser. The most precise part comes first. */
export function useTitle(...parts: string[]) {
  const { data } = useQuery(nodeQuery);
  const title = [...parts, data?.name, "VirtualFleet"].filter(Boolean).join(" · ");
  useEffect(() => {
    document.title = title;
  }, [title]);
}
