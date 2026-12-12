import type { Alert, AlertState } from "../../api/client";
import { stateColor } from "../../lib/colors";

const ORDER: AlertState[] = ["Firing", "Pending", "NoData", "Normal"];

export function StatusSummary({ alerts }: { alerts: Alert[] }) {
  const count = (s: AlertState) => alerts.filter((a) => a.state === s).length;
  const firing = count("Firing");
  const pending = count("Pending");

  const [headline, accent] =
    firing > 0
      ? [`${firing} ${firing === 1 ? "alert" : "alerts"} firing`, stateColor.Firing]
      : pending > 0
        ? [`No alerts firing, ${pending} pending`, stateColor.Pending]
        : ["All alerts normal", stateColor.Normal];

  return (
    <section className="panel status-summary" style={{ borderLeftColor: accent }}>
      <div className="muted">Alert status</div>
      <div className="status-headline">{headline}</div>
      <div className="status-counts">
        {ORDER.map((s) => (
          <span key={s}>
            <span className="swatch" style={{ background: stateColor[s] }} />
            {s === "NoData" ? "No data" : s} <b>{count(s)}</b>
          </span>
        ))}
      </div>
    </section>
  );
}
