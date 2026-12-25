<script lang="ts">
  import { onMount } from "svelte";
  let {
    api,
    id = 0,
    admin = false,
  }: {
    api: (path: string, data?: object) => Promise<any>;
    id?: number;
    admin?: boolean;
  } = $props();
  type Source = {
    history?: { time: string; items: number; warning: string }[];
    enabled: boolean;
    name: string;
    repository: string;
    write: boolean;
    code: string;
    metadata: string;
    warning: string;
  };
  let repository = $state("");
  let sources = $state<Source[]>([]),
    message = $state(""),
    index = $state(-1),
    title = $state(""),
    body = $state(""),
    busy = $state(false);
  async function load() {
    try {
      sources = await api("sources");
    } catch (e) {
      message = String(e);
    }
  }
  onMount(() => {
    void load();
  });
  async function register(i: number) {
    const s = sources[i];
    if (
      !confirm(
        s.name +
          (s.enabled
            ? " の調査と同期を停止しますか？"
            : " を調査対象に登録して同期を開始しますか？"),
      )
    )
      return;
    try {
      await api("register", { index: i, name: s.name, enabled: !s.enabled });
      await load();
    } catch (e) {
      message = String(e);
    }
  }
  async function sync(i: number) {
    try {
      await api("sync", { index: i });
      message = "同期を依頼しました。しばらくしてから状態を更新してください。";
    } catch (e) {
      message = String(e);
    }
  }
  async function issue() {
    if (
      busy ||
      index < 0 ||
      !confirm(sources[index].repository + " にこの件名と本文を送信しますか？")
    )
      return;
    busy = true;
    try {
      const result = await api("issue", {
        index,
        id,
        title,
        body,
        confirmed: true,
        repository: sources[index].repository,
      });
      message = "作成済み " + result.link;
      title = "";
      body = "";
    } catch (e) {
      message = String(e);
    } finally {
      busy = false;
    }
  }
</script>

{#if id && sources.some((s) => s.write)}
  <details class="panel">
    <summary>GitHub Issueの下書き</summary>
    <form
      onsubmit={(e) => {
        e.preventDefault();
        void issue();
      }}
    >
      <label>
        作成先<select bind:value={index}>
          <option value={-1}>選択してください</option>
          {#each sources as source, i}
            {#if source.write}<option value={i}>{source.repository}</option>{/if}
          {/each}
        </select>
      </label>
      <label>件名<input required bind:value={title} /></label><label>
        本文<textarea required bind:value={body}></textarea>
      </label>
      <p>ここに入力した件名と本文がGitHubに送信されます。個人情報と社外秘情報を除いてください。</p>
      <button disabled={busy || index < 0}>内容を確認して作成</button>
    </form>
  </details>
{:else if !id && (admin || sources.length)}
  <details class="panel">
    <summary>調査対象の同期</summary>
    {#if admin}
      <form
        onsubmit={async (e) => {
          e.preventDefault();
          try {
            await api("repositories", { repository });
            repository = "";
            message = "追加しました。調査対象に登録すると同期を開始します。";
            await load();
          } catch (err) {
            message = String(err);
          }
        }}
      >
        <label>
          許可されたGitHub組織のリポジトリ<input
            required
            placeholder="組織名/リポジトリ名"
            bind:value={repository}
          />
        </label><button>候補に追加</button>
      </form>
    {/if}
    {#each sources as s, i}
      {#if s.name}
        <h3>{s.name}　{s.repository}</h3>
        {#if admin}
          <button onclick={() => register(i)}>
            {s.enabled ? "対象から外す" : "調査対象に登録"}
          </button>
        {/if}
      {/if}
      {#if !s.enabled}{:else if s.repository}
        <p>コード　{s.code || "未取得"}<br />Issue・PR・リリース　{s.metadata || "未取得"}</p>
        {#if s.history?.length}
          <details>
            <summary>同期履歴（直近20回）</summary>
            {#each s.history as record}
              <p>
                {new Date(record.time).toLocaleString("ja-JP")}　{record.items}
                件　{record.warning || "成功"}
              </p>
            {/each}
          </details>
        {/if}
        {#if s.warning}<p class="error">{s.warning}</p>{/if}
        {#if admin}<button onclick={() => sync(i)}>今すぐ同期</button>{/if}
      {:else}
        <p>ローカルGit</p>
      {/if}
    {/each}
    <button onclick={load}>状態を更新</button>
  </details>
{/if}
{#if message}<p role="status">{message}</p>{/if}
