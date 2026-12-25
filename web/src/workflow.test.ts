import { expect, it } from "vitest";
import { remaining, walk } from "./workflow";
it("counts remaining transitions and preserves the visited choices", () => {
  const flow = [
    {
      title: "確認",
      text: "",
      choices: [
        { label: "短い", next: 2 },
        { label: "長い", next: 1 },
      ],
    },
    { title: "追加", text: "", choices: [{ label: "完了", next: 2 }] },
    { title: "結果", text: "", choices: null },
  ];
  expect(remaining(flow, 0)).toBe("あと 1〜2 ステップ");
  const state = walk({ flow, path: [1, 0], handoff: false, revision: "v1", approved: "dev" });
  expect(state.left).toBe("最後のステップ");
  expect(state.trail.map((t) => t.label)).toEqual(["長い", "完了"]);
});
