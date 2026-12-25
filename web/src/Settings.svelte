<script lang="ts" module>
  const events = {
    "question.created": "新着",
    "question.handoff": "引き継ぎ",
    "question.supplement": "補足",
    "question.resolved": "解決",
    "question.reopened": "再開",
    "investigation.review": "承認待ち",
    "investigation.failed": "調査失敗",
    "answer.published": "正式回答",
    "guidance.published": "手順公開",
    "clarification.requested": "確認依頼",
  };
  const periods = {
    images: "画像",
    videos: "動画",
    documents: "文書・その他",
    reports: "調査履歴",
    audit: "監査履歴",
  };
  export type Policy = {
    muted: string[];
    limits?: { keyword: string; level: number }[];
    response: string;
    groupSeconds: number;
    retention: Record<keyof typeof periods, number> & { enabled: boolean };
    name: string;
    dept: string;
    public: string;
    shareFiles?: boolean;
    reuse: boolean;
    level: number;
    rules?: string;
    restricted: boolean;
    groups?: string;
  };
</script>

<script lang="ts">
  import { onMount } from "svelte";
  let {
    policy,
    api,
    refresh,
  }: {
    policy: Policy;
    api: (path: string, data?: object) => Promise<any>;
    refresh: () => Promise<void>;
  } = $props();
  let draft = $state<Policy>(),
    terms = $state<Record<string, string>>({}),
    term = $state(""),
    meaning = $state(""),
    message = $state("");
  async function load() {
    try {
      terms = await api("terms");
    } catch (e) {
      message = String(e);
    }
  }
  onMount(() => {
    draft = structuredClone($state.snapshot(policy));
    draft.muted ??= [];
    draft.limits ??= [];
    void load();
  });
  async function save(path: string, data: object) {
    try {
      if (
        path === "policy" &&
        draft?.retention.enabled &&
        !confirm("期限を過ぎたデータの自動削除を有効にします。設定を保存しますか？")
      )
        return;
      await api(path, data);
      if (path === "terms") {
        term = "";
        meaning = "";
        await load();
      }
      await refresh();
      message = "保存しました。";
    } catch (e) {
      message = String(e);
    }
  }
</script>

<details class="panel">
  <summary>質問の受付と自動案内</summary>
  {#if draft}
    {#each ["name", "dept"] as key}
      <label>
        {key === "name" ? "名前" : "部署"}
        <select bind:value={draft[key as "name" | "dept"]}>
          <option value="required">必須</option>
          <option value="optional">任意</option>
          <option value="hidden">収集しない</option>
        </select>
      </label>
    {/each}
    <label>
      新しい質問の公開範囲<select bind:value={draft.public}>
        <option value="choice">質問者が選択（初期値は全員に公開）</option>
        <option value="private">非公開のみ</option>
      </select>
    </label>
    {#if draft.public === "choice"}
      <label class="check">
        <input
          type="checkbox"
          bind:checked={draft.shareFiles}
        />公開する添付資料を投稿者が選べるようにする（無効にすると過去の添付公開も解除）
      </label>
    {/if}
    <label class="check">
      <input
        type="checkbox"
        bind:checked={draft.restricted}
      />回答担当者が閲覧・回答できる質問を担当分に限る
    </label>
    {#if draft.restricted}
      <label>
        担当者と同じ質問を閲覧・対応できるグループ<textarea
          bind:value={draft.groups}
          placeholder="販売管理|回答担当者A|回答担当者B"
        ></textarea>
      </label>
      <p>
        1行1グループ。登録済みの回答担当者名を |
        で区切ります。担当者が決まるまでは管理者が対応します。
      </p>
    {/if}
    <label>
      自動案内の範囲<select bind:value={draft.level}>
        <option value={0}>0　AIを停止・手動対応</option>
        <option value={1}>1　すべて人が承認</option>
        <option value={2}>2　承認済みガイドの再利用</option>
        <option value={3}>3　指定した画面の表示確認を追加</option>
        <option value={4}>4　管理者が許可した個別案内を追加</option>
      </select>
    </label>
    <details>
      <summary>業務システム別の上限</summary>
      <p>
        登録した語句を本文に含む場合に適用します。複数一致時は最も低い段階を使います。1件以上設定すると未分類はAIを停止します。
      </p>
      {#each draft.limits ?? [] as limit, i}
        <label>システム名・識別語<input required bind:value={limit.keyword} /></label>
        <label>
          上限<select bind:value={limit.level}>
            {#each [0, 1, 2, 3, 4] as level}<option value={level}>段階 {level}</option>{/each}
          </select>
        </label>
        <button onclick={() => draft?.limits?.splice(i, 1)}>条件を外す</button>
      {/each}
      <button onclick={() => draft?.limits?.push({ keyword: "", level: 0 })}>条件を追加</button>
    </details>
    <label>
      担当者の回答目安（任意）<input
        maxlength="110"
        placeholder="例：平日の営業時間内に通常30分〜2時間"
        bind:value={draft.response}
      />
    </label>
    {#if draft.level >= 3}
      <label>
        自動案内を許可する条件（1行1件）<textarea
          rows="5"
          bind:value={draft.rules}
          placeholder="残高が見つかりません|残高照会"
        ></textarea>
      </label>
      <small>
        質問本文と完全一致する語句 | 表示項目名 の順で、区切りの前後に空白を入れずに登録してください。段階4では末尾に
        | と公開用の案内文も指定できます。更新や削除の指示は登録しないでください。<br />「?照会|表示期間|合計欄」のように先頭に半角の
        ? を付けると、質問「照会」に対してAIが選んだ表示項目だけを定型文で案内します。
      </small>
    {/if}
    {#if draft.level >= 2}
      <p>更新から90日未満のガイドの件名と本文が完全一致し、添付のない質問に限ります。</p>
    {/if}
    <details>
      <summary>外部通知の対象</summary>
      <p>通知ファイル・Webhook・Web Pushに反映します。アプリ内の未読は残ります。</p>
      {#each Object.entries(events) as [key, label]}
        <label class="check">
          <input
            type="checkbox"
            checked={!draft.muted.includes(key)}
            onchange={(e) => {
              if (draft)
                draft.muted = e.currentTarget.checked
                  ? draft.muted.filter((v) => v !== key)
                  : [...draft.muted, key];
            }}
          />{label}
        </label>
      {/each}
      <label>
        同じ質問・同じ種類の通知をまとめる秒数（0で無効）<input
          type="number"
          min="0"
          max="3600"
          bind:value={draft.groupSeconds}
        />
      </label>
    </details>
    <details>
      <summary>保存期間と自動削除</summary>
      <p>
        添付と調査履歴は最後の解決日から、監査履歴は記録日から数えます。未解決の添付は残します。添付を削除するとその質問の調査履歴も消えます。0日で無期限です。
      </p>
      {#each Object.entries(periods) as [key, label]}
        <label>
          {label}（日）<input
            type="number"
            min="0"
            max="36500"
            bind:value={draft.retention[key as keyof typeof periods]}
          />
        </label>
      {/each}
      <label class="check">
        <input
          type="checkbox"
          bind:checked={draft.retention.enabled}
        />毎時と起動時に期限切れデータを削除する
      </label>
    </details>
    <button onclick={() => draft && save("policy", draft)}>設定を保存</button>
  {/if}
</details>
<details class="panel">
  <summary>社内用語の辞書</summary>
  {#each Object.entries(terms) as [word, value]}
    <div class="actions">
      {word} → {value}<button
        onclick={() => {
          term = word;
          meaning = value;
        }}
      >
        編集
      </button><button onclick={() => save("terms", { term: word, meaning: "" })}>削除</button>
    </div>
  {/each}
  <form
    onsubmit={(e) => {
      e.preventDefault();
      void save("terms", { term, meaning });
    }}
  >
    <label>略称<input required bind:value={term} /></label><label>
      検索に追加する語句<input required bind:value={meaning} />
    </label>
    <button>用語を保存</button>
  </form>
</details>
{#if message}<p role="status">{message}</p>{/if}
