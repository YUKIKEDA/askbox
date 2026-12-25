import { afterEach, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/svelte";
import App from "./App.svelte";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
function mount(path: string, dev = false, list?: object[]) {
  vi.stubGlobal("scrollTo", vi.fn());
  history.replaceState(null, "", "#" + path);
  vi.stubGlobal(
    "EventSource",
    class {
      close() {}
    },
  );
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) => {
      const answer = {
        name: "dev",
        body: '**確認** <script>bad()</script><img src="https://example.invalid/foo">',
        created: "2026-01-01",
      };
      const data =
        path === "/api/me"
          ? { name: dev ? "dev" : "", setup: false, login: true }
          : path === "/api/related"
            ? []
            : (list ?? [
                {
                  id: 1,
                  title: "請求書",
                  body: "テスト",
                  files: [],
                  mine: false,
                  answers: [answer],
                },
              ]);
      return Response.json(data);
    }),
  );
  render(App);
}
it("requires author and content by default without collecting email", async () => {
  mount("new");
  const name = (await screen.findByLabelText("名前（必須）")) as HTMLInputElement;
  expect(name.required).toBe(true);
  expect((screen.getByLabelText("部署（任意）") as HTMLInputElement).required).toBe(false);
  expect((screen.getByLabelText("全員に公開する") as HTMLInputElement).checked).toBe(true);
  expect((screen.getByLabelText("お困りの内容") as HTMLTextAreaElement).required).toBe(true);
  expect(document.querySelector("input[type=email]")).toBeNull();
  expect(screen.queryByLabelText("件名")).toBeNull();
});
it("sanitizes Markdown and hides actions from unrelated readers", async () => {
  mount("q/1");
  expect((await screen.findByText("確認")).tagName).toBe("STRONG");
  expect(document.querySelector(".markdown script,.markdown img")).toBeNull();
  expect(screen.queryByText("解決しました")).toBeNull();
  expect(screen.queryByText("回答を投稿")).toBeNull();
});
it("shows developer actions", async () => {
  mount("q/1", true);
  expect(await screen.findByText("回答を投稿")).toBeTruthy();
});

it("separates active investigations, human action and requester follow-up", async () => {
  mount(
    "home",
    true,
    [
      { jobStatus: "running", stage: "回答案を作成", assignee: "dev", status: "assigned" },
      { jobStatus: "review", hasDraft: true },
      { jobStatus: "failed" },
      { jobStatus: "review", waitingReply: true },
      { status: "handoff", jobStatus: "approve" },
      { status: "guide", jobStatus: "approve" },
      { jobStatus: "queued" },
      { jobStatus: "review", solved: true },
    ].map((item, id) => ({
      ...item,
      id,
      title: "質問" + id,
      body: "",
      answers: [],
      created: "2026-01-01",
    })),
  );
  expect(await screen.findByText("AIが回答案を作成中")).toBeTruthy();
  expect(document.querySelector(".item .badge")?.textContent?.trim()).toBe("回答案を確認");
  expect(screen.getByRole("button", { name: /対応が必要.*3/ })).toBeTruthy();
  expect(screen.getByRole("button", { name: /自動調査中.*2/ })).toBeTruthy();
  expect(screen.getByRole("button", { name: /質問者の確認待ち.*2/ })).toBeTruthy();
});
