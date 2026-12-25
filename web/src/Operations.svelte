<script lang="ts">
  let { api }: { api: (path: string, data?: object) => Promise<any> } = $props();
  type Status = {
    quality?: {
      Reasons: string;
      Provider: string;
      Model: string;
      System: string;
      Total: number;
      Unchanged: number;
      Edited: number;
      Rejected: number;
      Failed: number;
      Self: number;
      Handoff: number;
      Reopened: number;
      Seconds: number;
      Tokens: number;
      USD: number;
      Priced: number;
    }[];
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
    {#if info.quality?.length}
      <h2>一次調査の品質</h2>
      <p>
        承認率は判定済みの調査が対象です。解決・引き継ぎ・再開は各質問の最新の調査に集計します。
      </p>
      {#each info.quality as v}
        <article>
          <strong>{v.System || "分類なし"}　{v.Provider} / {v.Model || "既定"}</strong>
          <p>調査 {v.Total}件・平均 {v.Seconds.toFixed(1)}秒・失敗 {v.Failed}件</p>
          <p>
            無修正 {v.Unchanged}件・修正 {v.Edited}件・却下 {v.Rejected}件
            {#if v.Unchanged + v.Edited + v.Rejected}
              （無修正承認率
              {Math.round((100 * v.Unchanged) / (v.Unchanged + v.Edited + v.Rejected))}%）
            {/if}
          </p>
          {#if v.Reasons}<p>却下理由　{v.Reasons}</p>{/if}
          <p>自己解決推定 {v.Self}件・引き継ぎ {v.Handoff}件・再開 {v.Reopened}件</p>
          <p>
            取得できた利用量 {v.Tokens || "不明"} {v.Tokens ? "トークン" : ""}・{v.Priced
              ? "概算 " + v.USD.toFixed(4) + " USD（単価と利用量がある" + v.Priced + "回分）"
              : "費用不明"}
          </p>
        </article>
      {/each}
    {/if}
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
