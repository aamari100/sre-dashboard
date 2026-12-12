// Times are shown in a fixed zone, never the browser's, so screenshots are
// identical on any machine: UTC unless the scenario sets a dashboard timezone.

const formatters = (timeZone: string) => ({
  time: new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZone }),
  clock: new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23", timeZone }),
  name: new Intl.DateTimeFormat("en-US", { timeZone, timeZoneName: "short" }),
});

const utc = formatters("UTC");
let zone = utc;
let hideName = false;

// setTimeZone switches the dashboard zone (IANA name; "" = UTC). hidden is
// Grafana's "Browser Time": the zone applies but its name is never shown.
export function setTimeZone(tz: string | undefined, hidden = false) {
  zone = tz && tz !== "UTC" ? formatters(tz) : utc;
  hideName = hidden;
}

export const formatTime = (ms: number) => zone.time.format(ms);
export const formatClock = (ms: number) => zone.clock.format(ms);
// formatTimeUTC is for pages that always show UTC (the on-call schedule).
export const formatTimeUTC = (ms: number) => utc.time.format(ms);

// zoneName is the dashboard zone's abbreviation at ms, e.g. "UTC" or "CST";
// "" in Browser Time.
export const zoneName = (ms: number) =>
  hideName ? "" : zone.name.formatToParts(ms).find((p) => p.type === "timeZoneName")?.value ?? "UTC";

function number(v: number): string {
  const a = Math.abs(v);
  const digits = a >= 100 ? 0 : a >= 10 ? 1 : 2;
  return v.toLocaleString("en-US", { maximumFractionDigits: digits });
}

// formatValue renders a value in a Grafana-style unit. "percent" is 0-100;
// "percentunit" is 0-1 and is scaled by 100 for display.
export function formatValue(v: number | null | undefined, unit: string): string {
  if (v === null || v === undefined) return "No data";
  switch (unit) {
    case "percent":
      return `${number(v)}%`;
    case "percentunit":
      return `${number(v * 100)}%`;
    case "ms":
      return `${number(v)} ms`;
    case "s":
      return `${number(v)} s`;
    case "reqps":
      return `${number(v)} req/s`;
    case "eps":
      return `${number(v)} err/s`;
    case "mib":
      return `${number(v)} MiB`;
    case "MBps":
      return `${number(v)} MB/s`;
    default:
      return number(v);
  }
}

const SPECIAL_ROWS: Record<string, string> = { host: "Host", latency: "Latency", traffic: "Traffic", errors: "Errors" };

export function serviceLabel(service: string): string {
  return SPECIAL_ROWS[service] ?? service;
}
