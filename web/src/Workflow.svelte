<script lang="ts">
  import { walk, type Guidance, type Job, type Step } from "./workflow";
  let {
    response = "",
    id,
    developer,
    mine,
    solved,
    answered,
    guidance,
    jobs = [],
    notes = [],
    assignee,
    send,
    busy,
  }: {
    response?: string;
    id: number;
    developer: boolean;
    mine: boolean;
    solved: boolean;
    answered: boolean;
    guidance?: Guidance;
    jobs?: Job[];
    notes?: string[];
    assignee?: string;
    send: (path: string, data: object) => Promise<void>;
    busy: boolean;
  } = $props();
  let progress = $derived(guidance ? walk(guidance) : null);
  let job = $derived(jobs[0]);
  let pending = $derived(job && ["running", "queued"].includes(job.status));
  let draft = $state<Step[]>([]),
    editing = $state(0),
    instruction = $state(""),
    detailed = $state(false),
    reason = $state(""),
    note = $state(""),
    preview = $state(false);
  let now = $state(Date.now());
  let editorOpen = $state(false);
  $effect(() => {
    if (!pending) return;
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });
  $effect(() => {
    if (!job || !developer || editing === job.id || pending) return;
    editing = job.id;
    editorOpen = !!job.report?.draft?.flow?.length;
    draft = job.report?.draft?.flow?.map((s) => ({ ...s, choices: s.choices ?? [] })) ?? [];
    if (!draft.length) draft = [{ title: "確認手順", text: "", choices: [] }];
  });
  const change = (path: string, data: object = {}) => send("questions/" + id + "/" + path, data);
  function choose(path: number[], handoff = false) {
    void change(handoff ? "handoff" : "step", { revision: guidance?.revision, path });
  }
  function addStep() {
    draft.push({ title: "", text: "", choices: [] });
  }
</script>

{#if guidance}
  {#if progress}
    <article class="panel guide">
      <div class="actions">
        <h2>解決の手順</h2>
        <span class="badge">{guidance.handoff ? "引き継ぎ済み" : progress.left}</span>
      </div>
      {#each progress.trail as past, i}
        <div class="past">
          <div><small>✓ {past.title}</small><br />{past.label}</div>
          {#if mine && !solved && !guidance.handoff}
            <button disabled={busy} onclick={() => choose(guidance!.path.slice(0, i))}>変更</button>
          {/if}
        </div>
      {/each}
      {#if guidance.handoff}
        <p>これまでの確認内容を開発者に引き継ぎました。</p>
      {:else}
        <h3>{guidance.path.length + 1}. {progress.node.title}</h3>
        <p class="pre">{progress.node.text}</p>
        {#if !solved && mine}
          {#each progress.node.choices ?? [] as choice, i}
            <button disabled={busy} class="option" onclick={() => choose([...guidance!.path, i])}>
              {choice.label}<span>→</span>
            </button>
          {/each}
          <div class="actions">
            <button
              class={progress.node.choices?.length ? "" : "primary"}
              disabled={busy}
              onclick={() => change("resolve")}
            >
              解決しました
            </button>
            <button disabled={busy} onclick={() => choose(guidance!.path, true)}>
              開発者に引き継ぐ
            </button>
          </div>
        {/if}
      {/if}
    </article>
  {/if}
{/if}
{#if !solved && !answered && !guidance && job && mine && !developer}
  <article class="panel waiting" role="status">
    {#if pending}
      <h2><span class="spin"></span>{job.stage || "調査の順番を待っています"}</h2>
      <p>受付から {Math.max(0, Math.floor((now - Date.parse(job.created)) / 1000))} 秒経過</p>
    {:else}
      <h2>回答待ちです。</h2>
    {/if}
    <p>
      {#if pending}
        {job.detailed ? "詳細調査は開始から最長20分です。" : "自動調査は開始から最長5分です。"}{#if
          job.estimate
        }
          直近の通常調査は平均約{job.estimate}秒でした。
        {/if}担当者の確認時間は別にかかります。
      {/if}
      {response
        ? "回答の目安　" + response
        : "担当者の回答時刻は未定です。"}<br />このページを閉じても、同じブラウザの<a href="#mine">
        自分の質問
      </a>から確認できます。
    </p>
  </article>
{/if}
{#if developer}
  <article class="panel review">
    <div class="actions">
      <h2>一次調査</h2>
      <small>{assignee ? "担当　" + assignee : "担当未設定"}</small>
      {#if !solved && !assignee}
        <button disabled={busy} onclick={() => change("assign")}>対応する</button>
      {/if}
    </div>
    {#each jobs as item, i}
      <details open={i === 0}>
        <summary>
          {new Date(item.created).toLocaleString("ja-JP")}　{item.stage || "調査待ち"}
        </summary>
        {#if item.instruction}<p>追加指示　{item.instruction}</p>{/if}
        {#if item.report?.warning}<p class="error">{item.report.warning}</p>{/if}
        {#if item.report?.draft}
          <small>
            {item.report.provider || "ローカル検索"} {item.report.model ?? ""}
            {item.report.millis ? "・" + (item.report.millis / 1000).toFixed(1) + "秒" : ""}
            {#if item.report.usage}
              　入力 {item.report.usage.prompt_tokens} / 出力
              {item.report.usage.completion_tokens} トークン
            {/if}
          </small>
          {#each
            [
              item.report.draft.facts,
              item.report.draft.hypotheses,
              item.report.draft.unknown,
              item.report.draft.next,
            ] as group, idx
          }
            {#if group?.length}
              <h3>{["確認事項", "仮説", "未確認事項", "次に確認すること"][idx]}</h3>
              {#each group as line}<p>{line}</p>{/each}
            {/if}
          {/each}
          {#each item.report.related ?? [] as match}
            <a class="side" href={"#q/" + match.id} target="_blank" rel="noopener">
              過去の質問　{match.title}
            </a>
          {/each}
          {#each item.report.code ?? [] as repo}
            <h3>{repo.name}　{repo.sha?.slice(0, 10)}</h3>
            {#each repo.history ?? [] as entry}<pre>{entry}</pre>{/each}
            {#if repo.error && repo.hits.length}<p class="error">{repo.error}</p>{/if}
            {#each repo.hits as hit}
              <p>{hit.path}　{hit.line ? hit.line + " 行" : ""}</p>
              <pre>{hit.text}</pre>
            {:else}
              <p>{repo.error ?? "該当箇所なし"}</p>
            {/each}
          {/each}
          {#if item.report.extracts}
            <details>
              <summary>添付から抽出したテキスト</summary>
              <pre>{item.report.extracts}</pre>
            </details>
          {/if}
        {/if}
      </details>
    {/each}
    {#if !solved}
      {#if pending}
        <button disabled={busy} onclick={() => change("cancel")}>調査を中止</button>
      {:else}
        <details>
          <summary>追加調査を依頼</summary>
          <label>調査の手がかり<textarea bind:value={instruction}></textarea></label>
          <label>
            <input type="checkbox" bind:checked={detailed} />詳細調査（最長20分・追加検索は最大4回）
          </label>
          <button disabled={busy} onclick={() => change("retry", { body: instruction, detailed })}>
            再調査する
          </button>
        </details>
      {/if}
      {#if
        job &&
        ["review", "failed"].includes(job.status) &&
        (!guidance?.path.length || guidance.handoff)
      }
        <details bind:open={editorOpen}>
          <summary>解決手順を編集・承認</summary>
          {#each draft as s, i}
            <section class="edit">
              {#if preview}
                <h3>{i + 1}. {s.title}</h3>
                <p class="pre">{s.text}</p>
                {#each s.choices ?? [] as c}<p>{c.label} → 手順 {c.next + 1}</p>{/each}
              {:else}
                <label>
                  手順 {i + 1}<input bind:value={s.title} placeholder="例：確定状態を確認する" />
                </label>
                <label>説明<textarea rows="3" bind:value={s.text}></textarea></label>
                {#each s.choices ?? [] as c, j}
                  <div class="branch">
                    <input aria-label="選択肢" bind:value={c.label} placeholder="選択肢" /><select
                      aria-label="次の手順"
                      bind:value={c.next}
                    >
                      {#each draft as dest, k}
                        <option value={k} disabled={k === i}>手順 {k + 1} {dest.title}</option>
                      {/each}
                    </select><button onclick={() => s.choices?.splice(j, 1)}>外す</button>
                  </div>
                {/each}
                <button
                  onclick={() => {
                    addStep();
                    s.choices?.push({ label: "", next: draft.length - 1 });
                  }}
                >
                  ＋ 分岐と手順を追加
                </button>
                {#if i === draft.length - 1 && i > 0}
                  <button
                    onclick={() => {
                      draft.pop();
                      for (const node of draft)
                        node.choices = node.choices?.filter((c) => c.next !== i) ?? [];
                    }}
                  >
                    末尾を削除
                  </button>
                {/if}
              {/if}
            </section>
          {/each}
          <div class="actions">
            <button onclick={() => (preview = !preview)}>
              {preview ? "編集に戻る" : "全体を確認"}
            </button>
            <label>
              却下理由（任意）<select bind:value={reason}>
                <option value="">未選択</option>
                {#each ["根拠不足", "誤った手順", "対象違い", "公開不可", "その他"] as r}
                  <option>{r}</option>
                {/each}
              </select>
            </label>
            <button disabled={busy} onclick={() => change("reject", { job: job.id, body: reason })}>
              却下
            </button>
            <button
              class="primary"
              disabled={busy || draft.some((s) => !s.title.trim() || !s.text.trim())}
              onclick={() => change("approve", { flow: draft, job: job.id })}
            >
              承認して公開
            </button>
          </div>
        </details>
      {/if}
    {/if}
    <details>
      <summary>内部メモ（{notes.length}）</summary>
      {#each notes as n}<p class="pre">{n}</p>{/each}
      {#if !solved}
        <textarea aria-label="内部メモ" bind:value={note}></textarea
        ><button
          disabled={busy || !note.trim()}
          onclick={async () => {
            await change("note", { body: note });
            note = "";
          }}
        >
          メモを追加
        </button>
      {/if}
    </details>
  </article>
{/if}

<style>
  article {
    display: grid;
    gap: 14px;
    min-width: 0;
  }
  .waiting {
    background: #f2f7ff;
  }
  .spin {
    display: inline-block;
    height: 18px;
    width: 18px;
    border-radius: 50%;
    margin-right: 10px;
    border: 3px solid #c5d9fc;
    border-top-color: #2358bb;
    animation: rotate 1s linear infinite;
  }
  @keyframes rotate {
    to {
      transform: rotate(360deg);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .spin {
      animation: none;
    }
  }
  summary {
    cursor: pointer;
    color: #204d99;
    font-weight: 600;
    padding: 8px 0;
  }
  details {
    border-top: 1px solid var(--line);
    min-width: 0;
  }
  pre {
    white-space: pre-wrap;
    max-height: 250px;
    overflow: auto;
    background: #f4f7fc;
    padding: 10px;
  }
  h3 {
    font-size: 16px;
    margin: 8px 0;
  }
  .edit {
    border-left: 3px solid #91b5ee;
    padding: 10px 14px;
    margin: 16px 0;
    display: grid;
    gap: 10px;
  }
  .branch {
    display: grid;
    grid-template-columns: 1fr 1fr auto;
    gap: 6px;
  }
  .branch > * {
    min-width: 0;
  }
  select {
    border-radius: 6px;
    border: 1px solid #889bb8;
    padding: 6px;
    font: inherit;
    color: inherit;
    background: white;
  }
  .past {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    border-left: 3px solid #65b294;
    padding-left: 14px;
  }
  .option {
    border: 1px solid #99b7df;
    display: flex;
    justify-content: space-between;
    padding: 14px;
    text-align: left;
  }
  .option:hover {
    background: #f3f7ff;
  }
  .guide {
    border-color: #b8cfe9;
  }
  .guide h3 {
    font-size: 19px;
  }
</style>
