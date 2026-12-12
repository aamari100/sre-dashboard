import type { ReactNode } from "react";
import type { K8sPages, Pod, TimeSpan } from "../../api/client";
import { formatTime, zoneName } from "../../lib/format";

interface Props {
  k8s: K8sPages;
  from: number;
  to: number;
}

// Shared time axis for the gateway and pod lifecycle timelines.
function useAxis(from: number, to: number) {
  const pct = (t: number) => ((Math.min(Math.max(t, from), to) - from) / (to - from)) * 100;
  const ticks: number[] = [];
  for (let t = Math.ceil(from / 60_000) * 60_000; t <= to; t += 60_000) ticks.push(t);
  return { pct, ticks };
}

function Axis({ ticks, pct }: { ticks: number[]; pct: (t: number) => number }) {
  return (
    <div className="sched-row">
      <div className="sched-label" />
      <div className="sched-track sched-axis">
        {ticks
          .filter((t) => (t / 60_000) % 5 === 0)
          .map((t) => (
            <span key={t} className="sched-tick" style={{ left: `${pct(t)}%` }}>
              {formatTime(t)}
            </span>
          ))}
      </div>
    </div>
  );
}

function Grid({ ticks, pct }: { ticks: number[]; pct: (t: number) => number }) {
  return (
    <>
      {ticks.map((t) => (
        <span key={t} className="sched-grid" style={{ left: `${pct(t)}%` }} />
      ))}
    </>
  );
}

function Bar({ span, cls, pct, children }: { span: TimeSpan; cls: string; pct: (t: number) => number; children?: ReactNode }) {
  const a = pct(Date.parse(span.from));
  const b = pct(Date.parse(span.to));
  return (
    <span className={`sched-shift ${cls}`} style={{ left: `${a}%`, width: `${b - a}%` }}>
      {children}
    </span>
  );
}

// Gateway access-log view: per upstream IP, when it served traffic and when
// it returned 5xx.
export function GatewayPage({ k8s, from, to }: Props) {
  const { pct, ticks } = useAxis(from, to);
  return (
    <main className="k8s-page">
      <section className="panel">
        <header className="panel-header">
          <h3>{k8s.gateway.title}</h3>
          <span className="muted">
            source: gateway access logs · <span className="legend-dot ok" /> 2xx <span className="legend-dot err" /> 5xx{" "}
            <span className="legend-dot none" /> no endpoint
          </span>
        </header>
        {k8s.gateway.rows.map((r) => (
          <div className="sched-row" key={r.ip}>
            <div className="sched-label mono">{r.ip}</div>
            <div className="sched-track">
              <Grid ticks={ticks} pct={pct} />
              {r.active?.map((s) => <Bar key={s.from} span={s} cls="gw-ok" pct={pct} />)}
              {r.errors?.map((s) => <Bar key={s.from} span={s} cls="gw-err" pct={pct} />)}
            </div>
          </div>
        ))}
        <Axis ticks={ticks} pct={pct} />
      </section>
    </main>
  );
}

// Pod lifecycle: one bar per pod from start to end within the range.
export function PodsPage({ k8s, from, to }: Props) {
  const { pct, ticks } = useAxis(from, to);
  const pods = k8s.pods.filter((p) => !p.end || Date.parse(p.end) > from);
  return (
    <main className="k8s-page">
      <section className="panel">
        <header className="panel-header">
          <h3>Pod lifecycle · namespace {k8s.namespace}</h3>
          <span className="muted">source: kube_pod_info / kube_pod_status · bars colored by deployment</span>
        </header>
        {pods.map((p) => (
          <div className="sched-row pod-row" key={p.name}>
            <div className="sched-label mono">{p.name}</div>
            <div className="sched-track">
              <Grid ticks={ticks} pct={pct} />
              <Bar span={{ from: p.start, to: p.end ?? new Date(to).toISOString() }} cls={`pod-${p.deployment}`} pct={pct}>
                <span className="pod-ip">{p.ip}</span>
              </Bar>
              {p.end && (
                <span className="pod-end" style={{ left: `${pct(Date.parse(p.end))}%` }}>
                  ✕ {p.reason}
                </span>
              )}
            </div>
          </div>
        ))}
        <Axis ticks={ticks} pct={pct} />
      </section>
    </main>
  );
}

// kubectl-style age: 3m58s, 1h51m.
function age(start: string, now: number): string {
  const s = Math.floor((now - Date.parse(start)) / 1000);
  if (s < 600) return `${Math.floor(s / 60)}m${s % 60}s`;
  if (s < 3600) return `${Math.floor(s / 60)}m`;
  if (s < 3 * 3600) return `${Math.floor(s / 3600)}h${Math.floor((s % 3600) / 60)}m`;
  return `${Math.floor(s / 3600)}h`;
}

// Current state, like `kubectl get pods -o wide`.
export function WorkloadsPage({ k8s, to }: Props) {
  const running = k8s.pods.filter((p: Pod) => !p.end);
  return (
    <main className="k8s-page">
      <section className="panel">
        <header className="panel-header">
          <h3>Pods · namespace {k8s.namespace}</h3>
          <span className="muted">current state</span>
        </header>
        <table className="table mono">
          <thead>
            <tr>
              <th>NAME</th>
              <th>READY</th>
              <th>STATUS</th>
              <th>RESTARTS</th>
              <th>AGE</th>
              <th>IP</th>
              <th>NODE</th>
              <th>IMAGE</th>
            </tr>
          </thead>
          <tbody>
            {running.map((p) => (
              <tr key={p.name}>
                <td>{p.name}</td>
                <td>1/1</td>
                <td>Running</td>
                <td>0</td>
                <td>{age(p.start, to)}</td>
                <td>{p.ip}</td>
                <td>{p.node}</td>
                <td>{p.image}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
      {k8s.deployments && (
        <section className="panel k8s-gap">
          <header className="panel-header">
            <h3>Deployments · namespace {k8s.namespace}</h3>
          </header>
          <table className="table mono">
            <thead>
              <tr>
                <th>NAME</th>
                <th>READY</th>
                <th>IMAGE</th>
                <th>MEMORY REQUEST</th>
                <th>MEMORY LIMIT</th>
              </tr>
            </thead>
            <tbody>
              {k8s.deployments.map((d) => (
                <tr key={d.name}>
                  <td>{d.name}</td>
                  <td>{d.ready}</td>
                  <td>{d.image}</td>
                  <td>{d.memoryRequest}</td>
                  <td>{d.memoryLimit}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </main>
  );
}

const DEPLOY_COLORS: Record<string, { fill: string; stroke: string }> = {
  payments: { fill: "#23406e", stroke: "#3d71d9" },
  "payments-canary": { fill: "#4a2f6e", stroke: "#9a6cf0" },
  "ledger-sync": { fill: "#2a4a44", stroke: "#2bb3a3" },
};
const GRAY = { fill: "#22262b", stroke: "#5a5f66" };

type Box = { x: number; y: number; w: number; h: number };

// Service map: client → gateway → services, each service fanning out to its
// pods, drawn inside the node they ran on at `topology.at`. Pod names only.
function ServiceMap({ k8s }: { k8s: K8sPages }) {
  const topo = k8s.topology!;
  const at = Date.parse(topo.at);
  const pods = k8s.pods.filter((p) => Date.parse(p.start) <= at && (!p.end || Date.parse(p.end) > at));
  const W = 1200, HEAD = 36, ROW = 28, GAP = 16;

  // Node boxes stacked on the right.
  const boxes: Record<string, Box> = {};
  const chips: { pod: Pod; box: Box }[] = [];
  let y = 0;
  for (const n of k8s.nodes ?? []) {
    const on = pods.filter((p) => p.node === n.name);
    const h = HEAD + on.length * ROW + 8;
    boxes[n.name] = { x: 720, y, w: 460, h };
    on.forEach((pod, i) => chips.push({ pod, box: { x: 736, y: y + HEAD + i * ROW, w: 428, h: 22 } }));
    y += h + GAP;
  }
  const H = y - GAP;

  // Services in order of first appearance as an edge target.
  const services: string[] = [];
  for (const e of topo.edges) if (e.to !== "edge-gateway" && !services.includes(e.to)) services.push(e.to);
  services.forEach((s, i) => (boxes[s] = { x: 480, y: (H * (i + 0.5)) / services.length - 22, w: 180, h: 44 }));
  boxes["client"] = { x: 10, y: H / 2 - 22, w: 100, h: 44 };
  boxes["edge-gateway"] = { x: 150, y: H / 2 - 30, w: 200, h: 60 };

  const curve = (a: Box, b: Box) => {
    if (a.x === b.x) {
      const x = a.x + a.w / 2;
      const [y1, y2] = a.y < b.y ? [a.y + a.h, b.y] : [a.y, b.y + b.h];
      return { d: `M${x},${y1} L${x},${y2}`, mx: x, my: (y1 + y2) / 2 };
    }
    const x1 = a.x + a.w, y1 = a.y + a.h / 2, x2 = b.x, y2 = b.y + b.h / 2, dx = (x2 - x1) / 2;
    return { d: `M${x1},${y1} C${x1 + dx},${y1} ${x2 - dx},${y2} ${x2},${y2}`, mx: (x1 + x2) / 2, my: (y1 + y2) / 2 };
  };

  return (
    <svg className="service-map" viewBox={`0 0 ${W} ${H + 4}`} width="100%">
      <defs>
        <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">
          <path d="M0,0 L10,5 L0,10 z" fill="#8e8e98" />
        </marker>
      </defs>
      {chips.map(({ pod, box }) => {
        const c = curve(boxes[pod.deployment] ?? boxes["edge-gateway"], box);
        const col = DEPLOY_COLORS[pod.deployment] ?? GRAY;
        return <path key={`fan-${pod.name}`} d={c.d} fill="none" stroke={col.stroke} strokeOpacity={0.45} strokeWidth={1.2} />;
      })}
      {topo.edges.map((e) => {
        const c = curve(boxes[e.from], boxes[e.to]);
        return (
          <g key={`${e.from}-${e.to}`}>
            <path d={c.d} fill="none" stroke="#8e8e98" strokeWidth={1.6} markerEnd="url(#arrow)" />
            {e.label && (
              <text x={c.mx + (boxes[e.from].x === boxes[e.to].x ? 8 : 0)} y={c.my - 6} className="map-label"
                textAnchor={boxes[e.from].x === boxes[e.to].x ? "start" : "middle"}>
                {e.label}
              </text>
            )}
          </g>
        );
      })}
      {(k8s.nodes ?? []).map((n) => {
        const b = boxes[n.name];
        return (
          <g key={n.name}>
            <rect x={b.x} y={b.y} width={b.w} height={b.h} rx={4} className="map-node" />
            <text x={b.x + 12} y={b.y + 22} className="map-title">{n.name}</text>
            <text x={b.x + 80} y={b.y + 22} className="map-sub">pod CIDR {n.podCIDR} · {n.zone}</text>
          </g>
        );
      })}
      {chips.map(({ pod, box }) => {
        const col = DEPLOY_COLORS[pod.deployment] ?? GRAY;
        return (
          <g key={pod.name}>
            <rect x={box.x} y={box.y} width={box.w} height={box.h} rx={3} fill={col.fill} stroke={col.stroke} />
            <text x={box.x + 10} y={box.y + 15} className="map-pod">{pod.name}</text>
          </g>
        );
      })}
      {["client", "edge-gateway", ...services].map((name) => {
        const b = boxes[name];
        const col = DEPLOY_COLORS[name] ?? GRAY;
        const sub = name === "edge-gateway" ? "access log: upstream IP" : name === "client" ? "" : "Service";
        return (
          <g key={name}>
            <rect x={b.x} y={b.y} width={b.w} height={b.h} rx={4} fill={col.fill} stroke={col.stroke} />
            <text x={b.x + b.w / 2} y={b.y + b.h / 2 + (sub ? -3 : 5)} textAnchor="middle" className="map-title">{name}</text>
            {sub && <text x={b.x + b.w / 2} y={b.y + b.h / 2 + 14} textAnchor="middle" className="map-sub">{sub}</text>}
          </g>
        );
      })}
    </svg>
  );
}

// Nodes with their pod CIDRs, plus a short runbook: the request path and
// notes. With a topology, a service map stands in for the table and path.
export function NodesPage({ k8s }: Props) {
  if (k8s.topology) {
    return (
      <main className="k8s-page">
        <section className="panel">
          <header className="panel-header">
            <h3>{k8s.topology.title}</h3>
            <span className="muted">service map · cluster prod-east · snapshot {formatTime(Date.parse(k8s.topology.at))} {zoneName(Date.parse(k8s.topology.at))}</span>
          </header>
          <ServiceMap k8s={k8s} />
        </section>
        <section className="panel k8s-gap">
          <header className="panel-header">
            <h3>{k8s.runbook.title}</h3>
            <span className="muted">docs / runbooks</span>
          </header>
          <ol className="runbook-notes">
            {k8s.runbook.notes?.map((n) => (
              <li key={n}>{n}</li>
            ))}
          </ol>
        </section>
      </main>
    );
  }
  return (
    <main className="k8s-page">
      <section className="panel">
        <header className="panel-header">
          <h3>Nodes</h3>
          <span className="muted">cluster prod-east</span>
        </header>
        <table className="table mono">
          <thead>
            <tr>
              <th>NAME</th>
              <th>STATUS</th>
              <th>POD CIDR</th>
              <th>ZONE</th>
            </tr>
          </thead>
          <tbody>
            {k8s.nodes?.map((n) => (
              <tr key={n.name}>
                <td>{n.name}</td>
                <td>{n.status}</td>
                <td>{n.podCIDR}</td>
                <td>{n.zone}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
      <section className="panel k8s-gap">
        <header className="panel-header">
          <h3>{k8s.runbook.title}</h3>
          <span className="muted">docs / runbooks</span>
        </header>
        <div className="runbook-path">
          {k8s.runbook.path?.map((box, i) => (
            <span key={box} className="runbook-step">
              {i > 0 && <span className="runbook-arrow">→</span>}
              <span className="runbook-box">{box}</span>
            </span>
          ))}
        </div>
        <ol className="runbook-notes">
          {k8s.runbook.notes?.map((n) => (
            <li key={n}>{n}</li>
          ))}
        </ol>
      </section>
    </main>
  );
}
