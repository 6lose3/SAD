import { useCallback, useEffect, useState } from "react";
import type { Page } from "../shared/types/navigation";
import { pageNames, readRoute } from "./navigation";

export function useHashRoute() {
  const [route, setRoute] = useState(readRoute);

  useEffect(() => {
    const change = () => setRoute(readRoute());
    window.addEventListener("hashchange", change);
    return () => window.removeEventListener("hashchange", change);
  }, []);

  useEffect(() => {
    document.title = `${pageNames[route.page]} · 济事通`;
  }, [route.page]);

  const navigate = useCallback((page: Page, id?: string) => {
    const hash = `#/${page}${id ? `/${id}` : ""}`;
    if (location.hash === hash) setRoute(readRoute());
    else location.hash = hash;
  }, []);

  return { route, navigate };
}
