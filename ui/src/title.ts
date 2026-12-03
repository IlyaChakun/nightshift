import { useEffect } from "react";

/** The tab title names the screen, so several tabs can be told apart. */
export function useTitle(screen: string) {
  useEffect(() => {
    document.title = `${screen} · Nightshift`;
  }, [screen]);
}
