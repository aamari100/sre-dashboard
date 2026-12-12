import type { Connections } from "../../api/client";

const W = 620;
const ROW = 58;
const BOX_W = 132;
const BOX_H = 30;

// A connection chart: left nodes linked to right nodes by curves that all
// bend through the middle, as Grafana's node graph draws dense links.
export function ConnMap({ conn }: { conn: Connections }) {
  const rows = Math.max(conn.left.length, conn.right.length);
  const height = rows * ROW + 16;
  const yOf = (list: string[], name: string) => {
    const off = ((rows - list.length) * ROW) / 2;
    return 8 + off + list.indexOf(name) * ROW + ROW / 2;
  };
  const x0 = 8 + BOX_W;
  const x1 = W - 8 - BOX_W;
  const mid = (x0 + x1) / 2;

  const box = (name: string, x: number, y: number) => (
    <g key={name + x}>
      <rect className="conn-box" x={x} y={y - BOX_H / 2} width={BOX_W} height={BOX_H} rx={3} />
      <text className="conn-label" x={x + BOX_W / 2} y={y + 4} textAnchor="middle">
        {name}
      </text>
    </g>
  );

  return (
    <section className="panel">
      <header className="panel-header">
        <h3>{conn.title}</h3>
      </header>
      <svg width="100%" viewBox={`0 0 ${W} ${height}`}>
        {conn.edges.map((e) => {
          const ya = yOf(conn.left, e.from);
          const yb = yOf(conn.right, e.to);
          return (
            <path
              key={e.from + e.to}
              d={`M${x0},${ya} C${mid},${ya} ${mid},${yb} ${x1},${yb}`}
              fill="none"
              stroke={conn.color}
              strokeWidth={1.6}
              opacity={0.85}
            />
          );
        })}
        {conn.left.map((n) => box(n, 8, yOf(conn.left, n)))}
        {conn.right.map((n) => box(n, x1, yOf(conn.right, n)))}
      </svg>
    </section>
  );
}
