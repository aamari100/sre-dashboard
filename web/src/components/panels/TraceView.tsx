import type { Trace } from "../../api/client";
import { useWidth } from "../../hooks/useWidth";

const ROW = 24;
const LEFT = 330; // span name column
const RULER = 26;
const SERVICE_COLORS = ["#5794f2", "#73bf69", "#ff9830", "#b877d9", "#f2cc0c", "#ff7383", "#8ab8ff", "#96d98d", "#ca95e5", "#ffb357"];

// A Tempo-style trace waterfall: span tree on the left, bars against a
// millisecond ruler on the right. Durations are labeled; start offsets are
// only shown by bar position, as in Grafana's trace view.
export function TraceView({ trace }: { trace: Trace }) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const byId = new Map(trace.spans.map((s) => [s.id, s]));
  const depth = (id: string): number => {
    const p = byId.get(id)?.parent;
    return p && byId.has(p) ? 1 + depth(p) : 0;
  };
  const services = [...new Set(trace.spans.map((s) => s.service))];
  const colorOf = (svc: string) => SERVICE_COLORS[services.indexOf(svc) % SERVICE_COLORS.length];
  const root = trace.spans[0];
  const end = Math.max(...trace.spans.map((s) => s.start + s.dur));
  const axisMax = Math.ceil(end / 50) * 50;
  const plotW = Math.max(0, width - LEFT - 16);
  const x = (ms: number) => LEFT + (ms / axisMax) * plotW;
  const height = RULER + trace.spans.length * ROW + 8;
  const ticks: number[] = [];
  for (let t = 0; t <= axisMax; t += 50) ticks.push(t);

  return (
    <section className="panel trace-panel">
      <header className="panel-header">
        <h3>
          {trace.title} <span className="muted">· {trace.traceId}</span>
        </h3>
        <div className="muted trace-meta">
          Start {trace.start} · Duration {root.dur}ms · Services {services.length} · Spans {trace.spans.length}
        </div>
      </header>
      <div ref={ref}>
        {width > 0 && (
          <svg width={width} height={height} className="trace-svg">
            {ticks.map((t) => (
              <g key={t}>
                <line className="trace-grid" x1={x(t)} x2={x(t)} y1={RULER - 6} y2={height} />
                <text className="trace-tick" x={x(t)} y={RULER - 10} textAnchor="middle">
                  {t}ms
                </text>
              </g>
            ))}
            {trace.spans.map((s, i) => {
              const y = RULER + i * ROW;
              const d = depth(s.id);
              const x0 = x(s.start);
              const x1 = x(s.start + s.dur);
              const labelRight = x1 + 6 + 48 < LEFT + plotW;
              return (
                <g key={s.id}>
                  {i % 2 === 1 && <rect className="trace-stripe" x={0} y={y} width={width} height={ROW} />}
                  <rect x={8 + d * 14} y={y + 8} width={4} height={8} fill={colorOf(s.service)} />
                  <text className="trace-name" x={18 + d * 14} y={y + 16}>
                    <tspan className="trace-svc">{s.service}</tspan> {s.op}
                  </text>
                  <rect x={x0} y={y + 5} width={Math.max(1, x1 - x0)} height={ROW - 10} rx={2} fill={colorOf(s.service)} />
                  <text
                    className="trace-dur"
                    x={labelRight ? x1 + 6 : x0 - 6}
                    y={y + 16}
                    textAnchor={labelRight ? "start" : "end"}
                  >
                    {s.dur}ms
                  </text>
                </g>
              );
            })}
          </svg>
        )}
      </div>
    </section>
  );
}
