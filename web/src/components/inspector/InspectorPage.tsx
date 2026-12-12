import type { Inspector } from "../../api/client";
import { formatClock } from "../../lib/format";

const TABS = ["Data", "Stats", "JSON", "Query"];

// A Grafana-style query inspector drawer: the request log for the panel's
// refreshes and the raw Prometheus response of the selected request.
export function InspectorPage({ inspector }: { inspector: Inspector }) {
  const sel = inspector.requests[inspector.selected];
  const url =
    `GET /api/datasources/proxy/uid/prometheus/api/v1/query_range` +
    `?query=${encodeURIComponent(sel.query)}&start=${sel.from / 1000}&end=${sel.to / 1000}&step=${sel.step}`;

  // Pretty-printed body, four [ts, "v"] pairs per line.
  const pairs = inspector.response.values.map(([t, v]) => `[${t}, "${v}"]`);
  const lines: string[] = [];
  for (let i = 0; i < pairs.length; i += 4) {
    lines.push("          " + pairs.slice(i, i + 4).join(", ") + (i + 4 < pairs.length ? "," : ""));
  }
  const body = [
    "{",
    '  "status": "success",',
    '  "data": {',
    '    "resultType": "matrix",',
    '    "result": [',
    "      {",
    `        "metric": ${JSON.stringify(inspector.response.metric)},`,
    '        "values": [',
    ...lines,
    "        ]",
    "      }",
    "    ]",
    "  }",
    "}",
  ].join("\n");

  return (
    <aside className="inspector">
      <header className="inspector-header">
        <h2>
          Inspect: <b>{inspector.panel}</b>
        </h2>
        <nav className="inspector-tabs">
          {TABS.map((t) => (
            <span key={t} className={t === "Query" ? "active" : undefined}>
              {t}
            </span>
          ))}
        </nav>
      </header>

      <section className="panel">
        <header className="panel-header">
          <h3>Request log</h3>
          <span className="muted">{inspector.requests.length} requests · this dashboard</span>
        </header>
        <table className="table">
          <thead>
            <tr>
              <th>#</th>
              <th>Started</th>
              <th>Panel</th>
              <th>Ref</th>
              <th>Range (UTC)</th>
              <th className="num">Step</th>
              <th>Cache</th>
              <th className="num">Status</th>
              <th className="num">Duration</th>
              <th className="num">Size</th>
            </tr>
          </thead>
          <tbody>
            {inspector.requests.map((r, i) => (
              <tr key={i} className={i === inspector.selected ? "selected-row" : undefined}>
                <td>{i + 1}</td>
                <td className="mono">{r.started}</td>
                <td className="cell-strong">{r.panel}</td>
                <td>{r.refId}</td>
                <td className="mono">
                  {formatClock(r.from)} → {formatClock(r.to)}
                </td>
                <td className="num">{r.step}s</td>
                <td>{r.cache}</td>
                <td className="num">{r.status}</td>
                <td className="num">{r.duration}</td>
                <td className="num">{r.size}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      <div className="inspector-grid">
        <section className="panel">
          <header className="panel-header">
            <h3>Request #{inspector.selected + 1}</h3>
            <span className="muted">refId {sel.refId}</span>
          </header>
          <pre className="code wrap">{url}</pre>
          <h4 className="inspector-sub">Stats</h4>
          <ul className="inspector-notes">
            {inspector.notes?.map((n) => (
              <li key={n}>{n}</li>
            ))}
          </ul>
        </section>
        <section className="panel">
          <header className="panel-header">
            <h3>Response</h3>
            <span className="muted">
              {sel.status} OK · {sel.size}
            </span>
          </header>
          <pre className="code">{body}</pre>
        </section>
      </div>
    </aside>
  );
}
