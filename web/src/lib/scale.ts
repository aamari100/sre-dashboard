// niceTicks returns evenly spaced ticks from 0 up to a round number >= max.
// A fixed step overrides the automatic spacing.
export function niceTicks(max: number, target = 4, fixedStep?: number): { ticks: number[]; top: number } {
  if (!(max > 0)) max = 1;
  let step = fixedStep ?? 0;
  if (!(step > 0)) {
    const raw = max / target;
    const mag = 10 ** Math.floor(Math.log10(raw));
    const norm = raw / mag;
    step = (norm <= 1 ? 1 : norm <= 2 ? 2 : norm <= 2.5 ? 2.5 : norm <= 5 ? 5 : 10) * mag;
  }
  const top = Math.ceil(max / step - 1e-9) * step;
  const ticks: number[] = [];
  for (let v = 0; v <= top + step / 2; v += step) ticks.push(Math.round(v * 1e9) / 1e9);
  return { ticks, top };
}

const MINUTE = 60_000;
const intervals = [1, 2, 5, 10, 15, 30, 60, 120, 180, 360, 720].map((m) => m * MINUTE);

// timeTicks returns UTC-aligned tick times in [from, to], at most maxTicks,
// or every fixedInterval ms when given.
export function timeTicks(from: number, to: number, maxTicks: number, fixedInterval?: number): number[] {
  const iv =
    fixedInterval && fixedInterval > 0
      ? fixedInterval
      : intervals.find((i) => (to - from) / i <= maxTicks) ?? intervals[intervals.length - 1];
  const ticks: number[] = [];
  for (let t = Math.ceil(from / iv) * iv; t <= to; t += iv) ticks.push(t);
  return ticks;
}
