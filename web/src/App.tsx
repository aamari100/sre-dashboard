import { useState } from "react";
import type { Alert } from "./api/client";
import { useDashboard } from "./hooks/useDashboard";
import { Header, RANGES, Variables } from "./components/layout/Header";
import { Sidebar } from "./components/layout/Sidebar";
import { Stat } from "./components/overview/Stat";
import { TimeSeries } from "./components/panels/TimeSeries";
import { StateTimeline } from "./components/panels/StateTimeline";
import { TraceView } from "./components/panels/TraceView";
import { StatusSummary } from "./components/sidebar/StatusSummary";
import { AlertTable } from "./components/sidebar/AlertTable";
import { ServiceTable } from "./components/sidebar/ServiceTable";
import { ConnMap } from "./components/sidebar/ConnMap";
import { InspectorPage } from "./components/inspector/InspectorPage";
import { AlertingPage } from "./components/alerting/AlertingPage";
import { GatewayPage, NodesPage, PodsPage, WorkloadsPage } from "./components/k8s/K8sPages";
import { seriesColor } from "./lib/colors";
import { serviceLabel, setTimeZone } from "./lib/format";

// The range can be fixed from the URL (?range=6h) for repeatable screenshots;
// without one the server's default (1h, or the scenario's range) applies.
function initialRange(): string | null {
  const r = new URLSearchParams(window.location.search).get("range");
  return r && RANGES.includes(r) ? r : null;
}

export default function App() {
  const [range, setRange] = useState(initialRange);
  const { data, error } = useDashboard(range);
  // ?view=inspect opens the query inspector as a drawer in place of the sidebar.
  const view = new URLSearchParams(window.location.search).get("view");
  const inspect = view === "inspect" && !!data?.inspector;
  const alerting = view === "alerting" && data?.alerting;
  const k8sView = data?.k8s && (view === "gateway" || view === "pods" || view === "workloads" || view === "nodes") ? view : null;
  const activeRange = range ?? data?.range ?? "";
  setTimeZone(data?.timezone, data?.timezoneHidden); // before any time below is formatted

  const changeRange = (r: string) => {
    setRange(r);
    const url = new URL(window.location.href);
    url.searchParams.set("range", r);
    window.history.replaceState(null, "", url);
  };

  return (
    <div
      className={`app${data && !data.live ? " frozen" : ""}${data?.greyscale ? " greyscale" : ""}`}
      data-ready={data ? "true" : undefined}
    >
      <Header
        title={data?.title}
        environment={data?.environment ?? "…"}
        range={activeRange}
        onRangeChange={changeRange}
        updatedAt={data?.now}
      />
      {data?.variables && !alerting && !k8sView && <Variables vars={data.variables} />}
      {error && <div className="error-banner">API error: {error.message}</div>}
      {alerting && <AlertingPage page={alerting} />}
      {data?.k8s && k8sView === "gateway" && <GatewayPage k8s={data.k8s} from={data.from} to={data.now} />}
      {data?.k8s && k8sView === "pods" && <PodsPage k8s={data.k8s} from={data.from} to={data.now} />}
      {data?.k8s && k8sView === "workloads" && <WorkloadsPage k8s={data.k8s} from={data.from} to={data.now} />}
      {data?.k8s && k8sView === "nodes" && <NodesPage k8s={data.k8s} from={data.from} to={data.now} />}
      {data && !alerting && !k8sView && (
        <div className={`layout${inspect ? " layout-inspect" : ""}${data.hideSidebar && !inspect ? " layout-full" : ""}`}>
          <main className="main">
            {data.stats.length > 0 && (
              <section className="stats">
                {data.stats.map((s) => (
                  <Stat key={s.id} stat={s} />
                ))}
              </section>
            )}
            {data.rows.filter((row) => !inspect || row.title !== "host").map((row) => (
              <section key={row.title} className="row">
                <h2 className="row-title">{serviceLabel(row.title)}</h2>
                <div className="row-panels" style={{ gridTemplateColumns: `repeat(${row.panels.length}, minmax(0, 1fr))` }}>
                  {row.panels.map((p) => (
                    <TimeSeries
                      key={p.id}
                      title={p.series ? p.title : `${serviceLabel(row.title)} · ${p.title}`}
                      panel={p}
                      from={data.from}
                      to={data.now}
                      xStep={data.xStep}
                      xLabelStep={data.xLabelStep}
                      color={seriesColor(p.id)}
                    />
                  ))}
                </div>
              </section>
            ))}
            {data.trace && !inspect && <TraceView trace={data.trace} />}
            {data.timeline && !inspect && (
              <StateTimeline
                alerts={data.timeline as unknown as Alert[]}
                from={data.from}
                to={data.now}
                xStep={data.xStep}
                xLabelStep={data.xLabelStep}
              />
            )}
            {inspect ? (
              <ServiceTable services={data.services} window={data.serviceWindow} />
            ) : (
              !data.hideAlerts && <StateTimeline
                alerts={data.alerts}
                from={data.from}
                to={data.now}
                xStep={data.xStep}
                xLabelStep={data.xLabelStep}
              />
            )}
          </main>
          {inspect ? (
            <InspectorPage inspector={data.inspector!} />
          ) : (
            !data.hideSidebar && <Sidebar>
              {!data.hideAlerts && <StatusSummary alerts={data.alerts} />}
              {!data.hideAlerts && <AlertTable alerts={data.alerts} group={data.alertGroup} interval={data.evalInterval} />}
              {data.connections ? (
                <ConnMap conn={data.connections} />
              ) : (
                <ServiceTable services={data.services} window={data.serviceWindow} />
              )}
            </Sidebar>
          )}
        </div>
      )}
    </div>
  );
}
