import { useEffect, useState } from "react";
import type { Calcs, Panel, Point } from "../../api/client";
import { useWidth } from "../../hooks/useWidth";
import { severityColor, stateColor } from "../../lib/colors";
import { formatClock, formatTime, formatValue, zoneName } from "../../lib/format";
import { niceTicks, timeTicks } from "../../lib/scale";

interface Props {
  title: string;
  panel: Panel;
  from: number;
  to: number;
  xStep?: number; // ms between time gridlines
  xLabelStep?: number; // ms between time labels; default xStep
  color: string; // single-series panels
}

interface Line {
  name: string;
  color: string;
  points: Point[];
  hidden?: boolean; // toggled off in the legend: not drawn, not scaled
  calcs: Calcs;
  axis?: "right";
  dashed?: boolean;
  dash?: string; // SVG dash pattern; overrides dashed
}

const dashOf = (l: Line) => l.dash ?? (l.dashed ? "6 4" : undefined);

// Grafana's classic default palette, used in order for multi-series panels.
const PALETTE = ["#7eb26d", "#eab839", "#6ed0e0", "#1f78c1", "#ef843c", "#e24d42"];

const M = { left: 72, right: 14, top: 10, bottom: 24 };

export function TimeSeries({ title, panel, from: dashFrom, to, xStep, xLabelStep, color }: Props) {
  const from = panel.from || dashFrom;
  const [ref, width] = useWidth<HTMLDivElement>();
  const [hover, setHover] = useState<number | null>(null);
  const { unit, threshold } = panel;

  const multi = !!panel.series;
  const lines: Line[] = panel.series
    ? panel.series.map((s, i) => ({
        name: s.name,
        color: panel.colors?.[i] ?? PALETTE[i % PALETTE.length],
        points: s.points,
        hidden: s.hidden,
        calcs: s.calcs,
        axis: s.axis,
        dashed: s.dashed,
        dash: s.dash,
      }))
    : [{ name: panel.id.split("/")[0], color, points: panel.points ?? [], calcs: panel.calcs }];
  // Stacked panels draw each line on top of the ones before it; base is
  // the line below, for the fill between them.
  const bases = new Map<string, Point[]>();
  if (panel.stack) {
    let below = lines[0]?.points.map((p) => ({ t: p.t, v: 0 as number | null })) ?? [];
    for (const l of lines) {
      if (l.hidden) continue;
      bases.set(l.name, below);
      l.points = l.points.map((p, i) => ({ t: p.t, v: p.v === null ? null : p.v + (below[i]?.v ?? 0) }));
      below = l.points;
    }
  }
  const visible = lines.filter((l) => !l.hidden);
  const height = multi ? 260 : 190;

  // New data invalidates any hovered index.
  useEffect(() => setHover(null), [panel]);

  const maxOf = (ls: Line[]) => {
    const vals = ls.flatMap((l) => l.points.flatMap((p) => (p.v === null ? [] : [p.v])));
    return vals.length ? Math.max(...vals) : 0;
  };
  const rightLines = visible.filter((l) => l.axis === "right");
  const max = maxOf(visible.filter((l) => l.axis !== "right"));
  const { ticks: upTicks, top } = niceTicks(
    panel.yMax ?? Math.max(max, threshold?.value ?? 0) * 1.1,
    multi ? 6 : 4,
    panel.yStep,
  );
  // Below zero (negative-Y lines): same tick step, down to yMin.
  const bottom = Math.min(panel.yMin ?? 0, 0);
  const tickStep = upTicks[1] - upTicks[0];
  const ticks = [...upTicks];
  for (let v = -tickStep; v >= bottom - tickStep / 2; v -= tickStep) ticks.push(Math.round(v * 1e9) / 1e9);
  // The right axis, as in Grafana's per-series "axis placement: right"
  // override: its own scale, tick labels tinted in the series color.
  const right = rightLines.length
    ? {
        ...niceTicks(panel.rightYMax ?? maxOf(rightLines) * 1.1, multi ? 6 : 4, panel.rightYStep),
        color: rightLines[0].color,
      }
    : null;
  const marginRight = right ? (panel.rightLabel ? 78 : 62) : M.right;

  const plotW = Math.max(0, width - M.left - marginRight);
  const plotH = height - M.top - M.bottom;
  const x = (t: number) => M.left + ((t - from) / (to - from)) * plotW;
  const y = (v: number) => M.top + ((top - v) / (top - bottom)) * plotH;
  const yRight = (v: number) => M.top + (1 - v / (right?.top ?? 1)) * plotH;
  const yFor = (l: Line) => (l.axis === "right" ? yRight : y);
  const unitOf = (l: Line) => (l.axis === "right" && panel.rightUnit) || unit;

  // All lines share the same time grid, so a hover index addresses each.
  const grid = lines[0]?.points ?? [];
  // A pinned tooltip shows whenever the pointer isn't hovering.
  const pinIdx = panel.pinTooltip ? grid.findIndex((p) => p.t >= panel.pinTooltip!) : -1;
  const active = hover ?? (pinIdx >= 0 ? pinIdx : null);
  const hoverT = active === null ? null : grid[active]?.t ?? null;
  const single = multi ? null : lines[0];
  const latest: Point | undefined =
    single && single.calcs.last !== null ? { t: single.calcs.lastT, v: single.calcs.last } : undefined;
  const readout = single ? (hover !== null ? single.points[hover] : latest) : undefined;

  const onMove = (e: React.PointerEvent<SVGSVGElement>) => {
    const px = e.clientX - e.currentTarget.getBoundingClientRect().left;
    if (px < M.left || px > M.left + plotW) return setHover(null);
    const t = from + ((px - M.left) / plotW) * (to - from);
    let best = 0;
    for (let i = 1; i < grid.length; i++) {
      if (Math.abs(grid[i].t - t) < Math.abs(grid[best].t - t)) best = i;
    }
    setHover(best);
  };

  const thColor = threshold ? severityColor[threshold.severity] ?? severityColor.critical : "";
  const showCalc = (c: "last" | "max") => !panel.legendCalcs?.length || panel.legendCalcs.includes(c);

  return (
    <section className="panel">
      <header className="panel-header">
        <h3>
          {title}
          {panel.timeOverride && <span className="time-badge panel-time-badge">Last {panel.timeOverride}</span>}
        </h3>
        {readout && (
          <span className="panel-readout">
            {formatValue(readout.v, unit)}
            <span className="muted"> @ {formatClock(readout.t)}</span>
          </span>
        )}
      </header>
      {panel.query && <div className="panel-query">{panel.query}</div>}
      <div className="chart" style={{ height }} ref={ref} onPointerLeave={() => setHover(null)}>
        {width > 0 && (
          <svg width={width} height={height} onPointerMove={onMove} onPointerLeave={() => setHover(null)}>
            {panel.bands.map((b, i) => {
              const x0 = x(Math.max(b.from, from));
              const x1 = x(Math.min(b.to, to));
              return (
                <g key={i}>
                  <rect x={x0} y={M.top} width={x1 - x0} height={plotH} fill={stateColor[b.state]} opacity={0.13} />
                  <rect x={x0} y={M.top} width={x1 - x0} height={3} fill={stateColor[b.state]} />
                </g>
              );
            })}

            {ticks.map((v) => (
              <g key={v}>
                <line className="grid" x1={M.left} x2={M.left + plotW} y1={y(v)} y2={y(v)} />
                <text className="tick" x={M.left - 8} y={y(v)} textAnchor="end" dominantBaseline="middle">
                  {formatValue(v, unit)}
                </text>
              </g>
            ))}
            {right?.ticks.map((v) => (
              <text
                key={`r${v}`}
                className="tick"
                x={M.left + plotW + 8}
                y={yRight(v)}
                dominantBaseline="middle"
                style={{ fill: right.color }}
              >
                {formatValue(v * (panel.rightLabelScale || 1), panel.rightUnit || unit)}
              </text>
            ))}
            {right && panel.rightLabel && (
              <text
                className="tick"
                transform={`translate(${width - 8},${M.top + plotH / 2}) rotate(90)`}
                textAnchor="middle"
                style={{ fill: right.color }}
              >
                {panel.rightLabel}
              </text>
            )}
            {timeTicks(from, to, Math.max(2, Math.floor(plotW / 55)), xStep).map((t) => (
              <line key={t} className="grid grid-v" x1={x(t)} x2={x(t)} y1={M.top} y2={M.top + plotH} />
            ))}
            {timeTicks(from, to, Math.max(2, Math.floor(plotW / 55)), xLabelStep ?? xStep).map((t) => (
              <text key={t} className="tick" x={x(t)} y={height - 6} textAnchor="middle">
                {formatTime(t)}
              </text>
            ))}

            {panel.stack &&
              visible.map((line) => {
                const base = bases.get(line.name) ?? [];
                const top = line.points.filter((p): p is { t: number; v: number } => p.v !== null);
                const bot = base.filter((p) => p.v !== null).reverse();
                if (!top.length) return null;
                const d = `${linePath(top, x, y)}${bot.map((p) => `L${x(p.t)},${y(p.v!)}`).join("")}Z`;
                return <path key={`fill-${line.name}`} d={d} fill={line.color} opacity={0.12} />;
              })}
            {visible.map((line) =>
              segments(line.points, panel.connectNulls).map((seg, i) => (
                <g key={`${line.name}-${i}`}>
                  {!multi && (
                    <path
                      d={`${linePath(seg, x, y)}L${x(seg[seg.length - 1].t)},${y(0)}L${x(seg[0].t)},${y(0)}Z`}
                      fill={line.color}
                      opacity={0.1}
                    />
                  )}
                  <path
                    d={linePath(seg, x, yFor(line))}
                    fill="none"
                    stroke={line.color}
                    strokeWidth={1.5}
                    strokeLinejoin="round"
                    strokeDasharray={dashOf(line)}
                  />
                </g>
              )),
            )}

            {panel.showPoints &&
              visible.map((line) =>
                line.points.map((p) =>
                  p.v === null ? null : (
                    <circle key={`${line.name}-${p.t}`} cx={x(p.t)} cy={yFor(line)(p.v)} r={2.5} fill={line.color} />
                  ),
                ),
              )}

            {threshold && (
              <g>
                <line
                  x1={M.left}
                  x2={M.left + plotW}
                  y1={y(threshold.value)}
                  y2={y(threshold.value)}
                  stroke={thColor}
                  strokeWidth={1.5}
                  strokeDasharray="6 4"
                />
                <text
                  className="threshold-label"
                  x={M.left + plotW - 4}
                  y={y(threshold.value) - 5}
                  textAnchor="end"
                  fill={thColor}
                >
                  {threshold.op} {formatValue(threshold.value, unit)}
                </text>
              </g>
            )}

            {hoverT !== null && (
              <g>
                <line className="crosshair" x1={x(hoverT)} x2={x(hoverT)} y1={M.top} y2={M.top + plotH} />
                {visible.map((line) => {
                  const v = line.points[active!]?.v;
                  return v === null || v === undefined ? null : (
                    <circle key={line.name} cx={x(hoverT)} cy={yFor(line)(v)} r={4} fill={line.color} stroke="#181b1f" strokeWidth={2} />
                  );
                })}
              </g>
            )}
            <line className="axis-line" x1={M.left} x2={M.left + plotW} y1={y(0)} y2={y(0)} />
            {panel.annotation && (
              <g>
                <line className="annotation-line" x1={x(panel.annotation.t)} x2={x(panel.annotation.t)} y1={M.top} y2={M.top + plotH} />
                <path
                  className="annotation-marker"
                  d={`M${x(panel.annotation.t)},${M.top + plotH - 6}l5,6h-10z`}
                />
              </g>
            )}
          </svg>
        )}
        {width > 0 && panel.annotation && (
          <div
            className="annotation-popover"
            style={{
              left: x(panel.annotation.boxFrom),
              width: x(panel.annotation.boxTo) - x(panel.annotation.boxFrom),
              top: M.top,
              height: plotH - 10,
            }}
          >
            <b>{panel.annotation.title}</b>
            {panel.annotation.text?.map((l) => (
              <div key={l} className="muted">
                {l}
              </div>
            ))}
            <div className="annotation-tags">
              {panel.annotation.tags?.map((t) => (
                <span key={t}>{t}</span>
              ))}
            </div>
          </div>
        )}
        {hoverT !== null && (
          <div className="tooltip" style={{ left: Math.min(x(hoverT) + 12, width - 190), top: M.top + 6 }}>
            <div className="muted">{formatClock(hoverT)} {zoneName(hoverT)}</div>
            {visible.map((line) => (
              <div key={line.name}>
                <span className="swatch" style={{ background: line.color }} />
                {multi && `${line.name}: `}
                {formatValue(line.points[active!]?.v, unitOf(line))}
              </div>
            ))}
          </div>
        )}
      </div>
      <footer className="legend">
        {lines.map((line) => {
          return (
            <span key={line.name} className={`legend-item${line.hidden ? " legend-hidden" : ""}`}>
              <span>
                {line.dash ? (
                  <svg className="swatch-svg" width="22" height="6">
                    <line x1="0" x2="22" y1="3" y2="3" stroke={line.color} strokeWidth="2" strokeDasharray={line.dash} />
                  </svg>
                ) : line.dashed ? (
                  <span className="swatch swatch-dashed" style={{ borderColor: line.color }} />
                ) : (
                  <span className="swatch" style={{ background: line.color }} />
                )}
                {line.name}
              </span>
              {showCalc("last") && (
                <span className="muted">
                  Last <b>{formatValue(line.calcs.last, unitOf(line))}</b>
                </span>
              )}
              {showCalc("max") && (
                <span className="muted">
                  Max <b>{formatValue(line.calcs.max, unitOf(line))}</b>
                </span>
              )}
            </span>
          );
        })}
        {threshold && (
          <span className="muted">
            <span className="swatch swatch-dashed" style={{ borderColor: thColor }} />
            Threshold {threshold.op} {formatValue(threshold.value, unit)}
          </span>
        )}
      </footer>
    </section>
  );
}

// segments splits points at gaps so the line breaks where there is no data.
// With connectNulls, missing samples are skipped and the line runs straight
// across them, like Grafana's "connect null values".
function segments(points: Point[], connectNulls = false): { t: number; v: number }[][] {
  const out: { t: number; v: number }[][] = [];
  let cur: { t: number; v: number }[] = [];
  for (const p of points) {
    if (p.v === null) {
      if (connectNulls) continue;
      if (cur.length) out.push(cur);
      cur = [];
    } else {
      cur.push({ t: p.t, v: p.v });
    }
  }
  if (cur.length) out.push(cur);
  return out;
}

function linePath(seg: { t: number; v: number }[], x: (t: number) => number, y: (v: number) => number) {
  return seg.map((p, i) => `${i ? "L" : "M"}${x(p.t).toFixed(1)},${y(p.v).toFixed(1)}`).join("");
}
