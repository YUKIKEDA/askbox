<script lang="ts">
  import { onMount } from "svelte";
  import GuideView, { type Guide } from "./Guide.svelte";
  import Settings, { type Policy } from "./Settings.svelte";
  let guides = $state<Guide[]>([]);
  let activeGuide = $derived(guides.find((g) => page === "guide/" + g.id));
  let matches = $derived(
    guides.filter(
      (g) =>
        !query ||
        JSON.stringify([g.title, ...g.flow.map((s) => s.title + s.text)])
          .toLowerCase()
          .includes(query.toLowerCase()),
    ),
  );
  import Preview from "./Preview.svelte";
  import Operations from "./Operations.svelte";
  import Sources from "./Sources.svelte";
  import Workflow from "./Workflow.svelte";
  import type { Guidance, Job } from "./workflow";
  import { marked } from "marked";
  import DOMPurify from "dompurify";
  type Answer = { id: number; accepted: boolean; name: string; body: string; created: string };
  type Question = {
    answerCount?: number;
    status?: string;
    review?: boolean;
    clarification?: string;
    guidance?: Guidance;
    jobs?: Job[];
    notes?: string[];
    assignee?: string;
    id: number;
    title: string;
    name: string;
    body: string;
    department: string;
    created: string;
    mine: boolean;
    public: boolean;
    solved: boolean;
    answers: Answer[];
    files: { shared?: boolean; id: string; name: string; size: number; type: string }[];
  };
  type Account = {
    inbox?: Record<number, string[]>;
    push?: string;
    policy?: Policy;
    name: string;
    admin: boolean;
    setup: boolean;
    login: boolean;
    output: boolean;
    pending: number;
  };
  let accounts = $state<string[]>([]),
    transfer = $state(""),
    inputCode = $state(""),
    developerName = $state("");
  let account = $state<Account>(),
    questions = $state<Question[]>([]),
    page = $state(""),
    term = $state(""),
    query = $state(""),
    filter = $state(0);
  let name = $state(""),
    department = $state(""),
    body = $state(""),
    shared = $state(false),
    reply = $state(""),
    login = $state(""),
    password = $state("");
  let error = $state(""),
    notice = $state(""),
    busy = $state(false),
    loaded = $state(false);
  let q = $derived(questions.find((q) => page === "q/" + q.id));
  type Report = {
    name: string;
    sha: string;
    error?: string;
    hits: { path: string; line: number; text: string }[];
  };
  let reports = $state<Report[] | null>(null);
  let investigating = $state(false);
  async function investigate(id: number) {
    investigating = true;
    try {
      const items = await api("investigate", { id });
      if (q?.id === id && account?.name) reports = items;
    } catch (e) {
      error = String(e);
    } finally {
      investigating = false;
    }
  }
  let queue = $state("");
  let filtered = $derived(
    questions.filter(
      (q) =>
        (page !== "mine" || q.mine) &&
        (page === "mine" ||
          !account?.name ||
          !queue ||
          (queue === "mine"
            ? q.assignee === account.name
            : queue === "review"
              ? q.review
              : queue === "handoff"
                ? q.status === "handoff"
                : questionStatus(q) === "未対応")) &&
        (filter === 0 || q.solved === (filter === 2)),
    ),
  );
  let mine = $derived(questions.filter((q) => q.mine));
  const questionStatus = (q: Question) =>
    q.solved
      ? "解決済み"
      : (q.answerCount ?? q.answers.length)
        ? "回答あり"
        : q.status === "handoff" || q.guidance?.handoff
          ? "引き継ぎ"
          : q.status === "guide" || q.guidance
            ? "案内あり"
            : q.status === "assigned" || q.assignee
              ? "対応中"
              : (q.status ?? q.jobs?.[0]?.status) === "review" && account?.name
                ? "確認待ち"
                : "未対応";
  const date = (s: string) =>
    new Date(s).toLocaleString("ja-JP", {
      month: "numeric",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  let revision = 0;
  async function togglePush(enable: boolean) {
    try {
      if (!account?.push || !window.isSecureContext || !("PushManager" in window))
        throw Error("HTTPSと通知対応ブラウザが必要です");
      const reg = await navigator.serviceWorker.register("/sw.js");
      await navigator.serviceWorker.ready;
      const old = await reg.pushManager.getSubscription();
      if (enable) {
        const sub =
          old ??
          (await reg.pushManager.subscribe({
            userVisibleOnly: true,
            applicationServerKey: account.push,
          }));
        const { endpoint, keys } = sub.toJSON();
        await api("push", { endpoint, keys });
        notice = "このブラウザへの通知を有効にしました（90日間）。";
      } else {
        await api("push", {});
        await old?.unsubscribe();
        notice = "通知を解除しました。";
      }
    } catch (e) {
      error = String(e);
    }
  }
  async function markRead(me: Account, id: number) {
    const events = me.inbox?.[id];
    if (!events?.length) return;
    try {
      await api("read", { id, events });
      if (account?.inbox === me.inbox) delete account!.inbox![id];
    } catch (e) {
      error = String(e);
    }
  }
  function readVisible() {
    if (q && account && loaded && !document.hidden) void markRead(account, q.id);
  }
  let related = $state<{ id: number; title: string }[]>([]);
  $effect(() => {
    const text = page === "new" ? body : q?.body;
    const exclude = q?.id ?? 0;
    related = [];
    if (!text || text.trim().length < 3) return;
    let expired = false;
    const timer = setTimeout(async () => {
      try {
        const matches = await api("related", { body: text.slice(0, 2000), exclude });
        if (!expired) related = matches;
      } catch {
        if (!expired) related = [];
      }
    }, 300);
    return () => {
      expired = true;
      clearTimeout(timer);
    };
  });
  let sharedFiles = $state<boolean[]>([]);
  let attachments = $state<File[]>([]);
  function attach(files: FileList | null | undefined) {
    if (!files?.length) return;
    if (attachments.length + files.length > 5) {
      error = "添付は5件までです";
      return;
    }
    attachments = [...attachments, ...Array.from(files)];
    error = "";
  }
  function submitQuestion() {
    const form = new FormData();
    form.set("name", name);
    form.set("department", department);
    form.set("body", body);
    form.set("public", String(shared));
    attachments.forEach((file, i) => {
      form.append("files", file);
      if (shared && sharedFiles[i] && account?.policy?.shareFiles) form.set("share_" + i, "true");
    });
    void send("questions", form);
  }
  async function api(path: string, data?: object) {
    const r = await fetch(
      "/api/" + path,
      data instanceof FormData
        ? { method: "POST", headers: { "X-Askbox-Upload": "1" }, body: data }
        : data
          ? {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify(data),
            }
          : {},
    );
    if (!r.ok) throw new Error((await r.text()).trim());
    return r.status === 204 ? null : r.json();
  }
  async function refresh() {
    const key = ++revision;
    try {
      const me: Account = await api("me");
      const library = me.policy ? await api("guides") : [];
      const developers =
        (page === "admin" || page.startsWith("q/")) && me.admin ? await api("accounts") : [];
      const list: Question[] = await api(
        page.startsWith("q/")
          ? "questions?id=" + encodeURIComponent(page.slice(2))
          : "questions?view=overview&q=" + encodeURIComponent(query),
      );
      if (key !== revision) return;
      if (loaded && !busy && account?.name === me.name) {
        const updated = list.find(
          (q) =>
            q.mine &&
            questions.some(
              (old) =>
                old.id === q.id &&
                (old.answerCount ?? old.answers.length) < (q.answerCount ?? q.answers.length),
            ),
        );
        if (updated) notice = "回答が届きました　" + updated.title;
      }
      guides = library;
      if (me.policy?.name === "hidden") name = "";
      if (me.policy?.dept === "hidden") department = "";
      if (me.policy?.public === "private") shared = false;
      account = me;
      accounts = developers;
      questions = list;
      loaded = true;
      readVisible();
    } catch (e) {
      error = String(e);
    }
  }
  function route() {
    transfer = "";
    inputCode = "";
    reports = null;
    page = location.hash.slice(1) || "home";
    query = "";
    term = "";
    filter = 0;
    queue = "";
    reply = "";
    password = "";
    notice = "";
    error = "";
    loaded = false;
    window.scrollTo(0, 0);
    void refresh();
  }
  onMount(() => {
    route();
    document.addEventListener("visibilitychange", readVisible);
    window.addEventListener("hashchange", route);
    const events = new EventSource("/api/updates");
    events.onmessage = () => {
      void refresh();
    };
    return () => {
      document.removeEventListener("visibilitychange", readVisible);
      events.close();
      window.removeEventListener("hashchange", route);
    };
  });
  async function send(path: string, data: object, next = "") {
    if (busy) return;
    busy = true;
    error = "";
    try {
      const result = await api(path, data);
      if (path === "access") {
        transfer = result.token ?? "";
        if (result.id && inputCode) {
          inputCode = "";
          next = "q/" + result.id;
        }
      }
      if (path === "accounts") {
        developerName = "";
        notice = "開発者の設定を更新しました。";
      }
      if (path === "questions") {
        attachments = [];
        sharedFiles = [];
        body = "";
        shared = false;
        next = "q/" + result.id;
      }
      if (path.endsWith("/answers")) reply = "";
      password = "";
      if (next && page !== next) location.hash = next;
      else await refresh();
    } catch (e) {
      error = String(e);
    } finally {
      busy = false;
    }
  }
  function search(e: SubmitEvent) {
    e.preventDefault();
    query = term.trim();
    void refresh();
  }
  function ask() {
    if (query) body = query;
    location.hash = "new";
  }
</script>

{#snippet edit(id: number, action: string, label: string, previous = "", answer = 0)}
  <details class="panel">
    <summary>{label}</summary>
    <form
      onsubmit={(e) => {
        e.preventDefault();
        const form = e.currentTarget;
        const body = String(new FormData(form).get("body"));
        void send("questions/" + id + "/" + action, { body, previous, answer }).then(() => {
          if (!error) {
            form.reset();
            form.closest("details")?.removeAttribute("open");
          }
        });
      }}
    >
      <label>{label}<textarea name="body" required rows="4" value={previous}></textarea></label>
      {#if action === "edit" || action === "supplement"}
        <small>
          質問の公開範囲で表示されます。既存の手順を取り下げ、未解決の場合は再調査します。
        </small>
      {/if}
      <button disabled={busy}>送信</button>
    </form>
  </details>
{/snippet}
{#snippet suggestions()}
  {#if related.length}
    <aside class="panel">
      <h2>似ている解決済みの質問</h2>
      {#each related as item}
        <a class="side" href={"#q/" + item.id} target="_blank" rel="noopener">{item.title} ↗</a>
      {/each}
    </aside>
  {/if}
{/snippet}
<header>
  <div class="wrap bar">
    <a class="brand" href="#home">
      <svg width="34" height="34" viewBox="0 0 36 36">
        <path fill="#1759d6" d="M2 10Q2 4 8 4H28Q34 4 34 10V23Q34 29 28 29H16L7 35V29Q2 28 2 23Z" />
        <path d="M10 22L17 11H20L26 22H22L18 15L14 22Z" fill="white" />
        <circle fill="#8ae6ff" cx="18" cy="22" r="2" />
      </svg>Askbox
    </a>
    <nav>
      <a class={{ active: page === "home" }} href="#home">ホーム</a><a
        class={{ active: page === "mine" }}
        href="#mine"
      >
        自分の質問
      </a><a class={{ active: page === "admin" }} href="#admin">
        {account?.setup ? "初期設定" : account?.name ? "開発者設定" : "開発者"}
      </a>
    </nav>
    <button class="primary" onclick={ask}>＋ 質問する</button>
  </div>
</header>
<main class="wrap">
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if notice}<button class="notice" onclick={() => (notice = "")}>{notice}　×</button>{/if}
  {#if !loaded && !account}
    <p>読み込み中…</p>
  {:else if page.startsWith("guide/")}
    <section class="narrow">
      <a href="#guides">← 操作ガイド一覧</a>
      {#if activeGuide}
        {#key activeGuide.id + activeGuide.updated}
          <GuideView guide={activeGuide} developer={!!account?.name} {send} {busy} />
        {/key}
      {:else if loaded}
        <p>このガイドは公開されていません。</p>
      {/if}
    </section>
  {:else if page === "guides"}
    <section class="narrow">
      <a href="#home">← ホーム</a>
      <h1>操作ガイド</h1>
      <form class="search" onsubmit={search}>
        <input type="search" aria-label="操作ガイドを検索" bind:value={term} /><button
          class="primary"
        >
          検索
        </button>
      </form>
      {#each matches as g}
        <a class="side panel" href={"#guide/" + g.id}>
          {g.retired ? "公開停止中　" : g.review ? "要再確認　" : ""}{g.title}
        </a>
      {:else}
        <p>該当するガイドはありません。</p>
      {/each}
    </section>
  {:else if page === "new"}
    <section class="narrow">
      <h1>質問する</h1>
      <form
        onsubmit={(e) => {
          e.preventDefault();
          submitQuestion();
        }}
      >
        <div class="fields">
          {#if account?.policy?.name !== "hidden"}
            <label>
              名前{account?.policy?.name === "optional" ? "（任意）" : ""}<input
                required={account?.policy?.name !== "optional"}
                maxlength="60"
                bind:value={name}
              />
            </label>
          {/if}
          {#if account?.policy?.dept !== "hidden"}
            <label>
              部署{account?.policy?.dept === "required" ? "" : "（任意）"}<input
                required={account?.policy?.dept === "required"}
                maxlength="60"
                bind:value={department}
              />
            </label>
          {/if}
        </div>
        <label>
          お困りの内容<textarea
            required={attachments.length === 0}
            onpaste={(e) => {
              if (e.clipboardData?.files.length) {
                e.preventDefault();
                attach(e.clipboardData.files);
              }
            }}
            ondragover={(e) => e.preventDefault()}
            ondrop={(e) => {
              if (e.dataTransfer?.files.length) {
                e.preventDefault();
                attach(e.dataTransfer.files);
              }
            }}
            rows="9"
            bind:value={body}
            placeholder="例：請求書の再発行ボタンが押せません"
          ></textarea>
        </label>
        {@render suggestions()}
        <label>
          資料を添付
          <input
            type="file"
            multiple
            accept=".png,.jpg,.jpeg,.webp,.csv,.txt,.log,.pdf,.docx,.pptx,.xlsx,.mp4,.mov,.webm"
            onchange={(e) => {
              attach(e.currentTarget.files);
              e.currentTarget.value = "";
            }}
          />
          <small>
            画像の貼り付けや、本文欄へのドロップもできます。添付は初期設定では本人と開発者だけに表示されます。
          </small>
        </label>
        {#each attachments as file, i}
          {#if ["image/png", "image/jpeg", "image/webp"].includes(file.type)}
            <Preview {file} name={file.name} />
          {/if}
          <div class="actions">
            {file.name}（{Math.ceil(file.size / 1024)} KB）<button
              type="button"
              onclick={() => {
                attachments.splice(i, 1);
                sharedFiles.splice(i, 1);
              }}
            >
              外す
            </button>
          </div>
        {/each}
        {#if account?.policy?.public !== "private"}
          <label class="check">
            <input type="checkbox" bind:checked={shared} />全利用者に公開する
          </label>
        {/if}
        {#if shared && account?.policy?.shareFiles}
          {#each attachments as file, i}
            <label class="check">
              <input type="checkbox" bind:checked={sharedFiles[i]} />{file.name}
              を全利用者に公開する
            </label>
          {/each}
        {/if}
        <small>
          {shared
            ? "名前・部署・質問と回答が全利用者に表示されます。"
            : "このブラウザと開発者だけが閲覧できます。"}
        </small>
        <button class="primary" disabled={busy}>質問を投稿</button>
      </form>
    </section>
  {:else if page === "admin"}
    <section class="narrow login">
      {#if account?.name}
        <h1>開発者設定</h1>
        <Sources {api} admin={account.admin} />
        {#if account.admin}
          <Operations {api} />
          {#if account.policy}<Settings policy={account.policy} {api} {refresh} />{/if}
          <details class="panel">
            <summary>開発者アカウント（{accounts.length}）</summary>
            {#each accounts as member}
              <div class="actions">
                {member}
                <button onclick={() => (developerName = member)}>変更</button>
                <button
                  onclick={() => {
                    if (confirm(member + " のアクセスを停止しますか？"))
                      void send("accounts", { name: member, disable: true });
                  }}
                >
                  停止
                </button>
              </div>
            {/each}
            <form
              onsubmit={(e) => {
                e.preventDefault();
                void send("accounts", { name: developerName, password });
              }}
            >
              <label>ユーザー名<input required bind:value={developerName} /></label>
              <label>
                新しいパスワード<input
                  type="password"
                  autocomplete="new-password"
                  required
                  bind:value={password}
                />
              </label>
              <button class="primary" disabled={busy}>
                {accounts.includes(developerName.trim()) ? "パスワードを変更" : "開発者を追加"}
              </button>
            </form>
          </details>
        {/if}
        <p>{account.name} でログイン中</p>
        <div class="panel">
          <h2>通知ファイル</h2>
          <p>{account.output ? "出力待ち " + account.pending + " 件" : "出力先が未設定です"}</p>
        </div>
        <div class="actions">
          <a href="#home">対応一覧へ</a><button onclick={() => send("logout", {}, "home")}>
            ログアウト
          </button>
        </div>
      {:else if account?.login}
        <h1>{account.setup ? "最初の管理者を登録" : "開発者ログイン"}</h1>
        <form
          onsubmit={(e) => {
            e.preventDefault();
            void send(account?.setup ? "setup" : "login", { name: login, password }, "home");
          }}
        >
          <label>ユーザー名<input required autocomplete="username" bind:value={login} /></label>
          <label>
            パスワード<input
              type="password"
              required
              autocomplete={account.setup ? "new-password" : "current-password"}
              bind:value={password}
            />
          </label>
          {#if account.setup}<small>パスワードは12〜72バイトで設定してください。</small>{/if}
          <button class="primary" disabled={busy}>
            {account.setup ? "管理者を登録" : "ログイン"}
          </button>
        </form>
      {:else}
        <p>ホストPCで初期設定を行ってください。</p>
      {/if}
    </section>
  {:else if page.startsWith("q/")}
    <section class="narrow">
      <a href="#home">← 質問一覧</a>
      {#if q}
        <div class="actions">
          <span class={["badge", { solved: q.solved }]}>
            {account?.name && q.review && !q.solved ? "承認待ち" : questionStatus(q)}
          </span><small>#{q.id}　{q.public ? "公開" : "非公開"}</small>
        </div>
        <h1>{q.title}</h1>
        {#if account?.admin && accounts.length}
          <label>
            対応する開発者<select
              value={q.assignee ?? ""}
              onchange={(e) => q && send("assign", { id: q.id, user: e.currentTarget.value })}
            >
              <option value="">未割り当て</option>
              {#each [account.name, ...accounts] as dev}<option value={dev}>{dev}</option>{/each}
            </select>
          </label>
        {/if}
        {#if account?.login && (q.mine || account.admin)}
          <details>
            <summary>別の端末に質問を移す</summary>
            <p>
              新しい端末の「自分の質問」にコードを入力すると、元の端末の質問者権限は失効します。
            </p>
            {#if transfer}
              <p><code>{transfer}</code>（10分間有効）</p>
              <button onclick={() => send("access", { action: "revoke", id: q.id })}>
                コードを無効にする
              </button>
            {:else}
              <button onclick={() => send("access", { action: "issue", id: q.id })}>
                移管コードを発行
              </button>
            {/if}
          </details>
        {/if}
        <small>{q.department} {q.name}　{date(q.created)}</small>
        {#if q.mine || account?.name}
          {#key q.id}
            <Workflow
              response={account?.policy?.response}
              id={q.id}
              developer={!!account?.name}
              mine={q.mine}
              solved={q.solved}
              answered={!!q.answers.length}
              jobs={q.jobs}
              guidance={q.guidance}
              notes={q.notes}
              assignee={q.assignee}
              {send}
              {busy}
            />
          {/key}
        {/if}
        {#if q.clarification && !q.solved}
          <article class="panel">
            <h2>開発者からの確認依頼</h2>
            <p class="pre">{q.clarification}</p>
          </article>
        {/if}
        {#if q.mine && !q.solved}{@render edit(q.id, "supplement", "質問に補足する")}{/if}
        {#if !q.answers.length && !q.solved && !q.jobs?.length}
          <p class="notice">
            {account?.name
              ? "未回答です。内容を確認して回答してください。"
              : "回答待ちです。後から「自分の質問」で確認できます。"}
          </p>
          {@render suggestions()}
        {/if}
        {#each q.answers as answer}
          <article class="panel">
            <h2>{answer.accepted ? "✓ ベストアンサー" : "開発者からの回答"}</h2>
            <small>{answer.name}　{date(answer.created)}</small>
            <div class="markdown">
              {@html DOMPurify.sanitize(marked.parse(answer.body, { async: false, breaks: true }), {
                FORBID_TAGS: ["img", "video", "audio", "style", "form", "svg", "math", "input"],
                FORBID_ATTR: ["style"],
              })}
            </div>
            {#if account?.admin || account?.name === answer.name}
              {@render edit(q.id, "editAnswer", "回答を修正", answer.body, answer.id)}
            {/if}
            {#if q.mine || account?.name}
              <button
                disabled={busy}
                onclick={() =>
                  send("questions/" + q.id + "/accept", { answer: answer.accepted ? 0 : answer.id })
                }
              >
                {answer.accepted ? "採択を解除" : "ベストアンサーにする"}
              </button>
            {/if}
          </article>
        {/each}
        {#if
          (q.mine || account?.name) && (!q.guidance || !q.mine || q.guidance.handoff || q.solved)
        }
          <button
            class={q.solved ? "" : "primary"}
            disabled={busy}
            onclick={() => send("questions/" + q.id + (q.solved ? "/reopen" : "/resolve"), {})}
          >
            {q.solved ? "質問を再開" : "解決しました"}
          </button>
        {/if}
        <article>
          {#if q.solved && account?.name}
            {#key q.id}
              <GuideView
                {api}
                admin={!!account?.admin}
                library={guides}
                source={q.id}
                flow={q.guidance?.flow}
                developer
                {send}
                {busy}
              />
            {/key}
          {/if}
          <h2>質問内容</h2>
          <p class="pre">{q.body}</p>
          {#if q.mine || account?.admin}
            {#key q.body}{@render edit(q.id, "edit", "質問を編集", q.body)}{/key}
            <details>
              <summary>質問の管理</summary>
              {#if q.mine}
                <button
                  disabled={busy}
                  onclick={() => {
                    if (
                      q &&
                      confirm("このブラウザの管理権限を失います。復旧には管理者の操作が必要です。")
                    )
                      void send("questions/" + q.id + "/forget", {}, "mine");
                  }}
                >
                  この端末から権限を消去
                </button>
              {/if}
              <button
                disabled={busy}
                onclick={() => {
                  if (q && confirm("質問、回答、添付、関連ガイドを削除します。元に戻せません。"))
                    void send("questions/" + q.id + "/delete", {}, "home");
                }}
              >
                質問を削除
              </button>
            </details>
          {/if}
          {#each q.files as f}
            {#if f.type.startsWith("image/")}
              <Preview url={"/api/files/" + f.id} name={f.name} />
            {/if}
            <a class="side" href={"/api/files/" + f.id} download={f.name}>
              {f.shared ? "公開添付　" : ""} {f.name}（{Math.ceil(f.size / 1024)} KB）
            </a>
          {/each}
        </article>
        {#if account?.name}
          {#key q.id}<Sources {api} id={q.id} />{/key}
        {/if}
        {#if account?.name && !q.solved}
          <article class="panel">
            <div class="actions">
              <h2>開発者用の調査</h2>
              {@render edit(q.id, "clarify", "手がかりが足りない場合の確認依頼")}
              <button disabled={investigating} onclick={() => q && investigate(q.id)}>
                {investigating ? "検索中…" : "ローカルのコードを検索"}
              </button>
            </div>
            {#if reports}
              {#each reports as report}
                <h3>{report.name} <small>{report.sha.slice(0, 10)}</small></h3>
                {#each report.hits as hit}
                  <p>{hit.path}　{hit.line}行目</p>
                  <pre>{hit.text}</pre>
                {:else}
                  <p>{report.error ?? "一致する箇所はありません。"}</p>
                {/each}
              {:else}
                <p>調査対象のリポジトリが設定されていません。</p>
              {/each}
            {/if}
          </article>
          <form
            onsubmit={(e) => {
              e.preventDefault();
              void send("questions/" + q.id + "/answers", { body: reply });
            }}
          >
            <label>回答内容<textarea required rows="5" bind:value={reply}></textarea></label>
            <button class="primary" disabled={busy}>回答を投稿</button>
          </form>
        {/if}
      {:else if loaded}
        <p>この質問を閲覧できません。</p>
      {/if}
    </section>
  {:else}
    {#if account?.setup}<a href="#admin" class="notice">初期設定　最初の管理者を登録する →</a>{/if}
    {#if page === "mine" && account?.login}
      <details class="panel">
        <summary>別の端末から質問を受け取る</summary>
        <form
          onsubmit={(e) => {
            e.preventDefault();
            void send("access", { action: "redeem", token: inputCode.trim() });
          }}
        >
          <label>
            移管コード<input required autocomplete="off" bind:value={inputCode} />
          </label><button disabled={busy}>質問を受け取る</button>
        </form>
      </details>
    {/if}
    {#if page === "mine" && account?.push}
      <details class="panel">
        <summary>タブを閉じた後も回答を受け取る</summary>
        <p>このブラウザの通知サービスに登録します。通知に質問内容は含みません。</p>
        <div class="actions">
          <button onclick={() => togglePush(true)}>通知を有効にする</button><button
            onclick={() => togglePush(false)}
          >
            解除する
          </button>
        </div>
      </details>
    {/if}
    {#if account?.inbox && Object.keys(account.inbox).length}
      <aside class="panel">
        <h2>未読のお知らせ（{Object.keys(account.inbox).length}件）</h2>
        {#each Object.keys(account.inbox).reverse() as id}
          <a class="side" href={"#q/" + id}>
            #{id}　{questions.find((item) => item.id === Number(id))?.title ?? "質問を確認する"}
          </a>
        {/each}
      </aside>
    {/if}
    <div class="hero">
      <svg class="art" viewBox="0 0 330 185" fill="none" aria-hidden="true">
        <ellipse cx="167" cy="160" rx="129" ry="9" fill="#cadaf8" />
        <path d="M53 59Q51 48 63 48H115L132 63H239Q248 63 248 73L241 151H66Z" fill="#275ac6" />
        <g transform="rotate(-10 145 90)">
          <rect
            x="89"
            y="24"
            width="102"
            height="114"
            rx="8"
            fill="#f9fcff"
            stroke="#a5c3fa"
            stroke-width="2"
          />
          <path
            d="M107 43h41m-41 13h67m-67 12h48"
            stroke="#86aef6"
            stroke-width="5"
            stroke-linecap="round"
          />
        </g>
        <g transform="rotate(9 185 85)">
          <rect
            x="142"
            y="29"
            width="87"
            height="108"
            rx="7"
            fill="white"
            stroke="#a5c3fa"
            stroke-width="2"
          />
          <path
            d="M158 49h26m-26 13h54m-54 13h44"
            stroke="#98baff"
            stroke-width="5"
            stroke-linecap="round"
          />
        </g>
        <path
          d="M65 151L76 89Q77 81 87 81H247Q257 81 254 91L240 149Q238 158 228 158H74Q64 158 65 151"
          fill="#5589ee"
        />
        <path d="M87 94h150" stroke="#84abfb" stroke-width="3" />
        <g stroke-width="7">
          <path d="M240 127l36 34" stroke="#183d91" stroke-width="15" stroke-linecap="round" />
          <circle cx="220" cy="106" r="34" fill="#eefaff" stroke="#183d91" />
          <path
            d="M204 106l11 10 19-21"
            stroke="#1b9d91"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </g>
        <path
          d="M36 89v22m-11-11h22m222-70v24m-12-12h24"
          stroke="#6198f7"
          stroke-width="4"
          stroke-linecap="round"
        />
        <circle cx="290" cy="97" r="5" fill="#4bb9ae" />
        <circle cx="66" cy="24" r="4" fill="#4bb9ae" />
      </svg>
      <h1>{account?.name ? "問い合わせ対応" : "どのようなことでお困りですか？"}</h1>
      <form class="search" onsubmit={search}>
        <svg
          aria-hidden="true"
          width="22"
          height="22"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
        >
          <circle cx="10" cy="10" r="7" />
          <path d="M15 15l6 6" />
        </svg>
        <input
          type="search"
          aria-label="質問を検索"
          placeholder="質問や回答を検索"
          bind:value={term}
        /><button class="primary">検索</button>
      </form>
    </div>
    <div class="grid">
      <section>
        <div class="actions">
          <h2>
            {query ? "「" + query + "」の検索結果" : page === "mine" ? "自分の質問" : "最近の質問"}
          </h2>
          <div class="tabs">
            {#each ["すべて", "未解決", "解決済み"] as label, i}
              <button class={{ active: filter === i }} onclick={() => (filter = i)}>{label}</button>
            {/each}
          </div>
        </div>
        {#if account?.name && page !== "mine"}
          <label class="queue-filter">
            対応状況
            <select bind:value={queue}>
              <option value="">すべての状況</option>
              <option value="open">未対応</option>
              <option value="mine">自分の担当</option>
              <option value="review">承認待ち</option>
              <option value="handoff">引き継ぎ</option>
            </select>
          </label>
        {/if}
        {#each filtered as q}
          <a href={"#q/" + q.id} class="item">
            <span class={["badge", { solved: q.solved }]}>
              {account?.name && q.review && !q.solved ? "承認待ち" : questionStatus(q)}
            </span>
            <div>
              <strong>{q.title}</strong>
              {#if q.title !== q.body}<p>{q.body}</p>{/if}
              <small>
                {q.department} {q.name}　·　{q.answerCount ?? q.answers.length} 件の回答　{date(
                  q.created,
                )}
                {q.public ? "" : "　非公開"}
              </small>
            </div>
          </a>
        {:else}
          <div class="empty">
            <h2>{query ? "該当する質問はありません" : "表示する質問はありません"}</h2>
            {#if queue || filter}
              <button
                onclick={() => {
                  queue = "";
                  filter = 0;
                }}
              >
                絞り込みを解除
              </button>
            {:else}
              <p>困っていることを開発者に相談できます。</p>
              <button onclick={ask}>
                {query ? "この内容で質問する" : "最初の質問を投稿する"} →
              </button>
            {/if}
          </div>
        {/each}
      </section>
      <aside class="panel">
        <div class="actions">
          <h2>操作ガイド</h2>
          <a href="#guides">一覧へ</a>
        </div>
        {#each matches.filter((g) => !g.retired).slice(0, 5) as g}
          <a class="side" href={"#guide/" + g.id}>{g.title}</a>
        {:else}
          <p>該当するガイドはありません。</p>
        {/each}
        <div class="actions">
          <h2>自分の質問</h2>
          <a href="#mine">すべて見る</a>
        </div>
        {#each mine.slice(0, 3) as q}
          <a href={"#q/" + q.id} class="side">
            <small>{questionStatus(q)}　{date(q.created)}</small>{q.title}
          </a>
        {:else}
          <p>
            {query
              ? "検索条件に合う投稿はありません。"
              : "投稿した質問と回答をここで確認できます。"}
          </p>
        {/each}
      </aside>
    </div>
  {/if}
</main>
