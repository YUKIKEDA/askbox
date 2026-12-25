<script lang="ts" module>
  import { walk, type Step } from "./workflow";
  export type Guide = {
    id: number;
    title: string;
    source?: number;
    updated: string;
    retired: boolean;
    review?: string;
    flow: Step[];
  };
</script>

<script lang="ts">
  let {
    guide,
    api,
    admin = false,
    library = [],
    source,
    flow,
    send,
    busy,
    developer,
  }: {
    api?: (path: string, data?: object) => Promise<any>;
    admin?: boolean;
    library?: Guide[];
    guide?: Guide;
    source?: number;
    flow?: Step[];
    send: (path: string, data: object, next?: string) => Promise<void>;
    busy: boolean;
    developer: boolean;
  } = $props();
  let versions = $state<Guide[]>([]),
    historyMessage = $state("");
  async function loadHistory() {
    if (!guide) return;
    try {
      const res = await fetch("/api/guides/" + guide.id + "/history");
      if (!res.ok) throw Error("履歴を取得できませんでした");
      versions = await res.json();
      historyMessage = versions.length ? "" : "過去の版はありません。";
    } catch (e) {
      historyMessage = String(e);
    }
  }
  let path = $state<number[]>([]),
    title = $state(""),
    draft = $state<Step[]>([]),
    editing = $state(false);
  let progress = $derived(
    guide && walk({ flow: guide.flow, path, approved: "", revision: "", handoff: false }),
  );
  function compare(old: Guide, current: Guide) {
    return Array.from({ length: Math.max(old.flow.length, current.flow.length) }, (_, i) => ({
      before: old.flow[i],
      after: current.flow[i],
    }));
  }
  let generating = $state(false),
    proposal = $state<{
      title: string;
      flow: Step[];
      conditions?: string[];
      term: string;
      meaning: string;
      related: number;
    }>(),
    error = $state(""),
    target = $state<Guide>();
  async function suggest() {
    if (
      !api ||
      !source ||
      generating ||
      !confirm("解決事例と採択済み回答・公開手順を設定済みのナレッジ用AIに送信しますか？")
    )
      return;
    generating = true;
    error = "";
    try {
      proposal = await api("proposal", { id: source });
    } catch (e) {
      error = String(e);
    } finally {
      generating = false;
    }
  }
  function adopt(update: boolean) {
    if (!proposal) return;
    target = update ? library.find((g) => g.id === proposal?.related) : undefined;
    title = proposal.title;
    draft = JSON.parse(JSON.stringify(proposal.flow));
    editing = true;
  }
  function edit() {
    target = undefined;
    title = guide?.title ?? "";
    draft = JSON.parse(
      JSON.stringify(guide?.flow ?? flow ?? [{ title: "", text: "", choices: [] }]),
    );
    editing = true;
  }
</script>

{#if guide && progress}
  <h1>{guide.title}</h1>
  {#if guide.review}
    <p class="notice">再確認中　{guide.review}。自動案内を停止しています。</p>
  {:else if !guide.retired}
    <button
      disabled={busy}
      onclick={() => {
        if (confirm("内容に誤りがあることを開発者に知らせますか？"))
          void send("flag", { id: guide?.id });
      }}
    >
      誤りを報告
    </button>
  {/if}
  <small>
    {guide.retired ? "公開停止中" : "公開中"}　更新
    {new Date(guide.updated).toLocaleDateString("ja-JP")}
  </small>
  {#each progress.trail as step, i}
    <p>
      {i + 1}. {step.title} → {step.label}
      <button onclick={() => (path = path.slice(0, i))}>選び直す</button>
    </p>
  {/each}
  <article class="panel">
    <small>手順 {path.length + 1}　{progress.left}</small>
    <h2>{progress.node.title}</h2>
    <p class="pre">{progress.node.text}</p>
    <div class="actions">
      {#each progress.node.choices ?? [] as choice, i}
        <button onclick={() => path.push(i)}>{choice.label}</button>
      {:else}
        <a href="#new">解決しない場合は質問する →</a>
      {/each}
    </div>
  </article>
{/if}
{#if developer && (!guide || guide.source)}
  {#if !editing}
    {#if source && api}
      <button disabled={generating || busy} onclick={suggest}>
        {generating ? "提案を作成中…" : "AIで操作ガイドを提案"}
      </button>
      {#if error}<p role="alert">{error}</p>{/if}
      {#if proposal}
        <article class="panel">
          <h3>{proposal.title}</h3>
          <p>適用条件　{proposal.conditions?.join(" / ") || "要確認"}</p>
          {#if admin && proposal.term && proposal.meaning}
            <button
              onclick={() => {
                if (proposal && confirm("同じ略称があれば上書きします。辞書に登録しますか？"))
                  void send("terms", { term: proposal.term, meaning: proposal.meaning });
              }}
            >
              用語候補　{proposal.term} → {proposal.meaning}
            </button>
          {/if}
          <button onclick={() => adopt(false)}>新規下書きに使う</button>
          {#each library.filter((g) => g.id === proposal?.related) as match}
            <p><a href={"#guide/" + match.id}>{match.title}</a></p>
            <button onclick={() => adopt(true)}>既存ガイドの改訂案を確認</button>
          {/each}
        </article>
      {/if}
    {/if}
    <button onclick={edit}>{guide ? "内容を改訂" : "解決事例から操作ガイドを作成"}</button>
    {#if guide?.source}
      <details
        class="panel"
        ontoggle={(e) => {
          if (e.currentTarget.open) void loadHistory();
        }}
      >
        <summary>改訂履歴と現在の版の比較</summary>
        {#if historyMessage}<p>{historyMessage}</p>{/if}
        {#each versions as old}
          <details>
            <summary>{new Date(old.updated).toLocaleString("ja-JP")}　{old.title}</summary>
            {#each compare(old, guide) as { before, after }, i}
              {#if JSON.stringify(before) !== JSON.stringify(after)}
                <h3>手順 {i + 1}</h3>
                {#if before}
                  <p class="pre"><del>{before.title}　{before.text}</del></p>
                  {#each before.choices ?? [] as c}
                    <p><del>{c.label} → {c.next + 1}</del></p>
                  {/each}
                {/if}
                {#if after}
                  <p class="pre"><ins>{after.title}　{after.text}</ins></p>
                  {#each after.choices ?? [] as c}
                    <p><ins>{c.label} → {c.next + 1}</ins></p>
                  {/each}
                {/if}
              {/if}
            {/each}
            <button
              onclick={() => {
                editing = true;
                title = old.title;
                draft = structuredClone($state.snapshot(old.flow));
              }}
            >
              この版を編集欄に戻す
            </button>
          </details>
        {/each}
      </details>
      <button
        disabled={busy}
        onclick={() => send("guides", { ...guide, retired: !guide.retired }, "guides")}
      >
        {guide.retired ? "再公開" : "公開を停止"}
      </button>
    {/if}
  {:else}
    <form
      class="panel"
      onsubmit={(e) => {
        e.preventDefault();
        void send(
          "guides",
          {
            ...(target ?? guide),
            title,
            source: source ?? guide?.source,
            flow: draft,
            retired: false,
          },
          "guides",
        );
      }}
    >
      <h2>操作ガイドの公開</h2>
      {#if target}
        <p>「{target.title}」を改訂し、根拠をこの質問に変更します。</p>
        {#each target.flow as previous}
          <p><del>{previous.title}　{previous.text}</del></p>
        {/each}
      {/if}
      <label>検索用の件名<input required bind:value={title} /></label>
      {#each draft as step, i}
        <label>手順 {i + 1}<input required bind:value={step.title} /></label>
        <label>案内文<textarea required bind:value={step.text}></textarea></label>
        {#each step.choices ?? [] as choice}
          <p>{choice.label} → 手順 {choice.next + 1}</p>
        {/each}
      {/each}
      <label class="check">
        <input
          type="checkbox"
          required
        />全利用者に公開できる内容で、個人情報や内部情報が含まれないことを確認しました
      </label>
      <div class="actions">
        <button disabled={busy} class="primary">承認して公開</button><button
          type="button"
          onclick={() => (editing = false)}
        >
          キャンセル
        </button>
      </div>
    </form>
  {/if}
{/if}
