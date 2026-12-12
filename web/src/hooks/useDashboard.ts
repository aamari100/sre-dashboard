import { useEffect, useState } from "react";
import { fetchDashboard, type DashboardView } from "../api/client";

const POLL_MS = 15_000;

interface State {
  data?: DashboardView;
  error?: Error;
}

// useDashboard loads the dashboard for a range (null = server default). It
// polls in live mode and fetches exactly once when the server clock is frozen.
export function useDashboard(range: string | null): State {
  const [state, setState] = useState<State>({});

  useEffect(() => {
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const load = () =>
      fetchDashboard(range)
        .then((data) => {
          if (cancelled) return;
          setState({ data });
          if (data.live) timer = setTimeout(load, POLL_MS);
        })
        .catch((error: Error) => {
          if (cancelled) return;
          setState((s) => ({ ...s, error }));
          timer = setTimeout(load, POLL_MS);
        });
    load();
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [range]);

  return state;
}
