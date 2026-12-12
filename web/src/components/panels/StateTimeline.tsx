import type { Alert, AlertState } from "../../api/client";
import { stateColor } from "../../lib/colors";
import { formatTime, serviceLabel, zoneName } from "../../lib/format";
import { timeTicks } from "../../lib/scale";

interface Props {
  alerts: Alert[];
  from: number;
  to: number;
  xStep?: number;
  xLabelStep?: number;
}

const STATES: AlertState[] = ["Normal", "Pending", "Firing", "NoData"];

export function StateTimeline({ alerts, from, to, xStep, xLabelStep }: Props) {
  const pct = (t: number) => `${((t - from) / (to - from)) * 100}%`;
  const ticks = timeTicks(from, to, 12, xStep);
  const labels = timeTicks(from, to, 12, xLabelStep ?? xStep);

  return (
    <section className="panel timeline">
      <header className="panel-header">
        <h3>Alert state timeline</h3>
        <div className="timeline-legend">
          {STATES.map((s) => (
            <span key={s}>
              <span className="swatch" style={{ background: stateColor[s] }} />
              {s === "NoData" ? "No data" : s}
            </span>
          ))}
        </div>
      </header>
      <div className="timeline-grid">
        {alerts.map((a) => (
          <div className="timeline-lane" key={a.name + a.service}>
            <div className="timeline-label">
              {a.name}
              <span className="muted"> · {serviceLabel(a.service)}</span>
            </div>
            <div className="timeline-track">
              {ticks.map((t) => (
                <div key={t} className="timeline-gridline" style={{ left: pct(t) }} />
              ))}
              {a.history.map((s) => (
                <div
                  key={s.from}
                  className="timeline-span"
                  style={{ left: pct(s.from), width: pct(from + (s.to - s.from)), background: stateColor[s.state] }}
                  title={`${s.state}: ${formatTime(s.from)}–${formatTime(s.to)} ${zoneName(s.to)}`}
                />
              ))}
            </div>
          </div>
        ))}
        <div className="timeline-lane timeline-axis">
          <div />
          <div className="timeline-track">
            {labels.map((t) => (
              <span key={t} className="timeline-tick" style={{ left: pct(t) }}>
                {formatTime(t)}
              </span>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
