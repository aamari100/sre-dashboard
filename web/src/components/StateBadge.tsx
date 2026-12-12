import type { AlertState } from "../api/client";
import { stateColor } from "../lib/colors";

export function StateBadge({ state }: { state: AlertState }) {
  return (
    <span className={`state-badge state-${state}`} style={{ borderColor: stateColor[state] }}>
      <span className="state-dot" style={{ background: stateColor[state] }} />
      {state === "NoData" ? "No data" : state}
    </span>
  );
}

export function SeverityTag({ severity }: { severity: string }) {
  return <span className="severity-tag">{severity}</span>;
}
