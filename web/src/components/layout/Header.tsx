import { formatClock, zoneName } from "../../lib/format";

interface Props {
  title?: string;
  environment: string;
  range: string;
  onRangeChange: (range: string) => void;
  updatedAt?: number;
}

export const RANGES = ["15m", "30m", "1h", "6h", "24h"];

export function Header({ title, environment, range, onRangeChange, updatedAt }: Props) {
  return (
    <header className="header">
      <div className="header-title">
        <h1>{title || "SRE Overview"}</h1>
        <span className="env-badge">{environment}</span>
      </div>
      <div className="header-controls">
        <div className="range-picker" role="group" aria-label="Time range">
          {RANGES.map((r) => (
            <button key={r} className={r === range ? "active" : undefined} onClick={() => onRangeChange(r)}>
              Last {r}
            </button>
          ))}
        </div>
        <span className="muted">
          Updated {updatedAt === undefined ? "—" : `${formatClock(updatedAt)} ${zoneName(updatedAt)}`.trim()}
        </span>
      </div>
    </header>
  );
}

// Variables is Grafana's template variable bar: one label + value per variable.
export function Variables({ vars }: { vars: { name: string; value: string }[] }) {
  return (
    <div className="variables">
      {vars.map((v) => (
        <span key={v.name} className="variable">
          <span className="variable-name">{v.name}</span>
          <span className="variable-value">{v.value} ▾</span>
        </span>
      ))}
    </div>
  );
}
