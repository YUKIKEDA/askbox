import { afterEach, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/svelte";
import App from "./App.svelte";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
function mount(path: string, dev = false) {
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
            : [
                {
                  id: 1,
                  title: "請求書",
                  body: "テスト",
                  files: [],
                  mine: false,
                  answers: [answer],
                },
              ];
      return Response.json(data);
    }),
  );
  render(App);
}
it("requires author and content by default without collecting email", async () => {
  mount("new");
  const name = (await screen.findByLabelText("名前")) as HTMLInputElement;
  expect(name.required).toBe(true);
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
