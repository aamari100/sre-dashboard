import { Fragment } from "react";
import type { Alert } from "../../api/client";
import { formatTime, formatValue, serviceLabel, zoneName } from "../../lib/format";
import { SeverityTag, StateBadge } from "../StateBadge";

const NO_DATA_LABEL: Record<Alert["noData"], string> = {
  normal: "Normal",
  nodata: "No data",
  alerting: "Alerting",
};

interface Props {
  alerts: Alert[];
  group?: string;
  interval: string;
}

export function AlertTable({ alerts, group, interval }: Props) {
  return (
    <section className="panel">
      <header className="panel-header">
        <h3>Alert rules</h3>
        <span className="muted">
          {group && <>Group <b>{group}</b> · </>}evaluated every {interval}
        </span>
      </header>
      <table className="table">
        <thead>
          <tr>
            <th>Alert</th>
            <th>State</th>
            <th>Severity</th>
            <th className="num">Value</th>
            <th>Condition</th>
            <th>Active since</th>
          </tr>
        </thead>
        <tbody>
          {alerts.map((a) => (
            <Fragment key={a.name}>
              <tr className={a.expr ? "has-expr" : undefined}>
                <td>
                  <div className="cell-strong">{a.name}</div>
                  <div className="muted">{serviceLabel(a.service)}</div>
                </td>
                <td>
                  <StateBadge state={a.state} />
                </td>
                <td>
                  <SeverityTag severity={a.severity} />
                </td>
                <td className="num">{formatValue(a.value, a.unit)}</td>
                <td>
                  {!a.expr && (
                    <>
                      {a.op} {formatValue(a.threshold, a.unit)}
                    </>
                  )}
                  <div className="muted">
                    for {a.for}
                    {!a.expr && a.reducer !== "last" && ` · ${a.reducer} ${a.window}`}
                  </div>
                  <div className="muted">no data → {NO_DATA_LABEL[a.noData]}</div>
                </td>
                <td>{a.activeSince === null ? "—" : `${formatTime(a.activeSince)} ${zoneName(a.activeSince)}`}</td>
              </tr>
              {a.expr && (
                <tr>
                  <td colSpan={6} className="expr">
                    {a.expr}
                  </td>
                </tr>
              )}
            </Fragment>
          ))}
        </tbody>
      </table>
    </section>
  );
}
