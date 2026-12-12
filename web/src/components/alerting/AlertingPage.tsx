import type { AlertingPage as Page, PolicyNode, Shift } from "../../api/client";
import { formatTimeUTC } from "../../lib/format";

// Grafana-style alerting overview: rule definitions, the notification policy
// tree, contact points and the on-call schedule behind the paging receiver.
export function AlertingPage({ page }: { page: Page }) {
  return (
    <main className="alerting">
      <div className="alerting-col">
        <section className="panel">
          <header className="panel-header">
            <h3>Alert rules</h3>
            <span className="muted">{page.folder ?? "folder search · group latency"}</span>
          </header>
          {page.rules.map((r) => (
            <div key={r.name} className="rule-card">
              <div className="rule-head">
                <b>{r.name}</b>
                <span className="muted">{r.summary}</span>
              </div>
              <pre className="code wrap">{r.expr}</pre>
              <div className="rule-meta">
                Evaluate every <b>{r.interval}</b> · Pending period <b>{r.for}</b>
              </div>
              <div className="chips">
                {Object.entries(r.labels).map(([k, v]) => (
                  <span key={k} className="chip">
                    {k}={v}
                  </span>
                ))}
              </div>
            </div>
          ))}
        </section>
        <section className="panel">
          <header className="panel-header">
            <h3>Contact points</h3>
          </header>
          <table className="table">
            <thead>
              <tr>
                <th>Name</th>
                <th>Integration</th>
                <th>Target</th>
              </tr>
            </thead>
            <tbody>
              {page.contactPoints.map((c) => (
                <tr key={c.name}>
                  <td className="cell-strong mono">{c.name}</td>
                  <td>{c.integration}</td>
                  <td className="muted">{c.target}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      </div>
      <div className="alerting-col">
        <section className="panel">
          <header className="panel-header">
            <h3>Notification policies</h3>
          </header>
          <Policy node={page.policy} root />
        </section>
        <ScheduleView schedule={page.schedule} />
      </div>
    </main>
  );
}

function Policy({ node, root, index }: { node: PolicyNode; root?: boolean; index?: number }) {
  return (
    <div className={`policy${root ? " policy-root" : ""}`}>
      <div className="policy-row">
        {root ? <b>Default policy</b> : <span className="policy-index">{index}</span>}
        {!root &&
          node.matchers?.map((m) => (
            <span key={m} className="chip mono">
              {m}
            </span>
          ))}
        <span className="policy-receiver">
          → <b className="mono">{node.receiver}</b>
        </span>
        {node.continue && <span className="chip chip-warn">continue matching</span>}
        {node.groupWait && <span className="muted">group_wait {node.groupWait}</span>}
        {node.groupBy && <span className="muted">group_by [{node.groupBy.join(", ")}]</span>}
      </div>
      {node.children?.map((c, i) => (
        <Policy key={i} node={c} index={i + 1} />
      ))}
    </div>
  );
}

function ScheduleView({ schedule }: { schedule: Page["schedule"] }) {
  const from = Date.parse(schedule.from);
  const to = Date.parse(schedule.to);
  const pct = (t: number) => `${((Math.min(Math.max(t, from), to) - from) / (to - from)) * 100}%`;
  // The smallest tick step (minutes) that keeps the axis at 12 ticks or fewer.
  const stepMin = [2, 5, 10, 15, 30, 60, 120, 180].find((m) => (to - from) / (m * 60_000) <= 12) ?? 360;
  const ticks: number[] = [];
  for (let t = from; t <= to; t += stepMin * 60_000) ticks.push(t);

  const row = (label: string, shifts: Shift[], cls: string) => (
    <div className="sched-row" key={label}>
      <div className="sched-label">{label}</div>
      <div className="sched-track">
        {ticks.map((t) => (
          <span key={t} className="sched-grid" style={{ left: pct(t) }} />
        ))}
        {shifts
          .filter((s) => Date.parse(s.to) > from && Date.parse(s.from) < to)
          .map((s) => {
            const a = Date.parse(s.from);
            const b = Date.parse(s.to);
            return (
              <span
                key={s.who + s.from}
                className={`sched-shift ${cls}`}
                style={{ left: pct(a), width: `calc(${pct(b)} - ${pct(a)})` }}
              >
                {s.who}
                {s.note && <span className="muted"> · {s.note}</span>}
              </span>
            );
          })}
      </div>
    </div>
  );

  return (
    <section className="panel">
      <header className="panel-header">
        <h3>On-call · {schedule.name}</h3>
        <span className="muted">
          {formatTimeUTC(from)}–{formatTimeUTC(to)} UTC
        </span>
      </header>
      {schedule.layers.map((l) => row(l.name, l.shifts, "shift-layer"))}
      {row("Overrides", schedule.overrides ?? [], "shift-override")}
      <div className="sched-row">
        <div className="sched-label" />
        <div className="sched-track sched-axis">
          {ticks.map((t) => (
            <span key={t} className="sched-tick" style={{ left: pct(t) }}>
              {formatTimeUTC(t)}
            </span>
          ))}
        </div>
      </div>
      {(schedule.overrides?.length ?? 0) > 0 && (
        <table className="table sched-overrides">
          <thead>
            <tr>
              <th>Override</th>
              <th>From (UTC)</th>
              <th>To (UTC)</th>
              <th>Note</th>
            </tr>
          </thead>
          <tbody>
            {schedule.overrides!.map((s) => (
              <tr key={s.who + s.from}>
                <td className="cell-strong">{s.who}</td>
                <td className="mono">{formatTimeUTC(Date.parse(s.from))}</td>
                <td className="mono">{formatTimeUTC(Date.parse(s.to))}</td>
                <td className="muted">{s.note}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
