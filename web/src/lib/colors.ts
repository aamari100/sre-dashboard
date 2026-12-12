import type { AlertState } from "../api/client";

export const stateColor: Record<AlertState, string> = {
  Normal: "#73bf69",
  Pending: "#ff9830",
  Firing: "#f2495c",
  NoData: "#8e8e98",
};

export const severityColor: Record<string, string> = {
  critical: "#f2495c",
  warning: "#ff9830",
};

const metricColor: Record<string, string> = {
  request_rate: "#5794f2",
  error_rate: "#b877d9",
  p99_latency: "#fade2a",
  cpu: "#73bf69",
  memory: "#8ab8ff",
};

export function seriesColor(panelId: string): string {
  return metricColor[panelId.split("/")[1]] ?? "#5794f2";
}
