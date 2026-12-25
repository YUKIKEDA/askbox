<script lang="ts">
  let { api }: { api: (path: string, data?: object) => Promise<any> } = $props();
  type Status = {
    time: string;
    stats: Record<string, number>;
    missing: string[];
    history: { ID: number; Actor: string; Action: string; Created: string }[];
    webhook: boolean;
    push: boolean;
  };
  let info = $state<Status>(),
    message = $state("");
  async function load() {
    try {
      info = await api("operations");
      message = "";
    } catch (e) {
      message = String(e);
    }
  }
</script>

<details
  class="panel"
  ontoggle={(e) => {
    if (e.currentTarget.open) void load();
  }}
>
  <summary>稼働状況と監査履歴</summary>
  {#if message}<p>{message}</p>{/if}
  {#if info}
    <p>{new Date(info.time).toLocaleString("ja-JP")} <button onclick={load}>再取得</button></p>
    <div class="stats">
      {#each Object.entries(info.stats) as [name, count]}
        <div><small>{name}</small><br /><strong>{count}</strong></div>
      {/each}
    </div>
    <p>Webhook {info.webhook ? "設定済み" : "無効"}　Web Push {info.push ? "設定済み" : "無効"}</p>
    <p>PATHで検出できないツール　{info.missing?.join("、") || "なし"}</p>
    <h2>最近の操作（最大100件）</h2>
    {#each info.history as row}
      <p>
        <small>{new Date(row.Created).toLocaleString("ja-JP")} {row.Actor}</small><br />{row.ID
          ? "#" + row.ID
          : ""}
        {row.Action}
      </p>
    {/each}
  {/if}
</details>

<style>
  .stats {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(115px, 1fr));
    gap: 10px;
  }
  .stats div {
    padding: 12px;
    background: #eff5ff;
    border-radius: 8px;
  }
  .stats strong {
    font-size: 22px;
  }
</style>
