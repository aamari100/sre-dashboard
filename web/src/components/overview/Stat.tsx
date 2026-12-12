import type { Stat as StatData } from "../../api/client";
import { formatValue } from "../../lib/format";

const REDUCER_LABEL: Record<StatData["reducer"], string> = {
  last: "Last",
  max: "Max",
  min: "Min",
  avg: "Mean",
};

export function Stat({ stat }: { stat: StatData }) {
  const subtitle = [REDUCER_LABEL[stat.reducer], stat.subtitle].filter(Boolean).join(" · ");
  return (
    <div className={`stat status-${stat.status}`}>
      <div className="stat-header">
        <span className="stat-title">{stat.title}</span>
        {stat.timeOverride && <span className="time-badge">Last {stat.timeOverride}</span>}
      </div>
      <div className="stat-value">{formatValue(stat.value, stat.unit)}</div>
      <div className="stat-subtitle">{subtitle || " "}</div>
    </div>
  );
}
