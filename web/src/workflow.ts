export type Step = {
  title: string;
  text: string;
  choices: { label: string; next: number }[] | null;
};
export type Guidance = {
  flow: Step[];
  path: number[];
  revision: string;
  handoff: boolean;
  approved: string;
};
export type Report = {
  history?: string[];
  name: string;
  sha: string;
  hits: { path: string; line: number; text: string }[];
  error?: string;
};
export type Job = {
  detailed?: boolean;
  estimate?: number;
  id: number;
  created: string;
  stage: string;
  status: string;
  instruction?: string;
  report?: {
    provider: string;
    model?: string;
    millis?: number;
    usage?: { prompt_tokens: number; completion_tokens: number };
    warning: string;
    extracts: string;
    code?: Report[];
    related?: { title: string; id: number }[];
    draft?: {
      facts?: string[];
      hypotheses?: string[];
      next?: string[];
      unknown?: string[];
      flow?: Step[];
    };
  };
};
export function remaining(nodes: Step[], index: number) {
  const memo = new Map<number, [number, number]>();
  function visit(i: number): [number, number] {
    const saved = memo.get(i);
    if (saved) return saved;
    const children = (nodes[i]?.choices ?? []).map((c) => visit(c.next));
    const range: [number, number] = children.length
      ? [1 + Math.min(...children.map((c) => c[0])), 1 + Math.max(...children.map((c) => c[1]))]
      : [0, 0];
    memo.set(i, range);
    return range;
  }
  const [lo, hi] = visit(index);
  return hi === 0 ? "最後のステップ" : "あと " + lo + (lo === hi ? "" : "〜" + hi) + " ステップ";
}
export function walk(g: Guidance) {
  let current = 0;
  const trail = g.path.map((i) => {
    const node = g.flow[current],
      choice = node.choices![i];
    current = choice.next;
    return { title: node.title, label: choice.label };
  });
  return { current, trail, node: g.flow[current], left: remaining(g.flow, current) };
}
