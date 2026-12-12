import type { ServiceRow } from "../../api/client";
import { stateColor } from "../../lib/colors";
import { formatValue } from "../../lib/format";

const COLUMNS = [
  { metric: "request_rate", label: "Request rate" },
  { metric: "error_rate", label: "Error rate" },
  { metric: "p99_latency", label: "p99 latency" },
];

export function ServiceTable({ services, window }: { services: ServiceRow[]; window?: string }) {
  return (
    <section className="panel">
      <header className="panel-header">
        <h3>Services ({window ? `avg ${window}` : "current"})</h3>
      </header>
      <table className="table">
        <thead>
          <tr>
            <th>Service</th>
            {COLUMNS.map((c) => (
              <th key={c.metric} className="num">
                {c.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {services.map((s) => (
            <tr key={s.name}>
              <td className="cell-strong">{s.name}</td>
              {COLUMNS.map((c) => {
                const cell = s.cells.find((x) => x.metric === c.metric);
                const flagged = cell?.state === "Firing" || cell?.state === "Pending";
                return (
                  <td key={c.metric} className="num">
                    {flagged && cell && (
                      <span className="state-dot" title={cell.state} style={{ background: stateColor[cell.state as "Firing" | "Pending"] }} />
                    )}
                    {formatValue(cell?.value, cell?.unit ?? "short")}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
