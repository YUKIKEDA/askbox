# Askbox

Windows向けの社内Q&Aツール。RC1はローカル評価用のリリース候補版です。実際の社員情報、業務資料、秘密を含むリポジトリは使用しないでください。

[RC1の検証結果](design/rc1.md) ・ [導入時の確認](design/site-check.md)

## 手元で試す

ビルド済みの `dist/askbox.exe` がある場合はプロジェクト直下で次を実行します。

```powershell
pwsh -NoProfile -File scripts/local.ps1
```

[http://127.0.0.1:8080](http://127.0.0.1:8080) を開き、画面右上の「初期設定」で最初の管理者を登録します。ポートが使用中なら `-Listen 127.0.0.1:8081` を追加できます。初期設定はホストPCのループバック接続に限ります。

1. 通常ウィンドウで管理者を登録し、別のInPrivateウィンドウを質問者として開きます。
2. 質問者から架空の質問を投稿します。質問と回答は初期状態で全員に公開されます。添付は管理者が公開を許可し、投稿者が選択したものだけが全員に公開されます。小さなテキストファイルだけでも投稿できます。
3. 「対応一覧」から質問を開いて回答し、質問者側で「この回答で解決」を押します。
4. `.local/events/` に新着と解決のJSONが出力されます。Teams等への転送はありません。永続データは `.local/data/` に保存します。Ctrl+Cで停止します。

ブラウザのCookieを消すと投稿者の権限を失います。現段階はブラウザの共通Cookieを質問ごとの権限に紐付けています。管理者権限のあるブラウザでは全件を閲覧できます。

## ソースからビルド

WindowsでGo 1.27、Node.jsとnpm、Git、golangci-lint v2、Edgeを用意します。ビルドは先にSvelteの成果物を作り、Goに埋め込みます。

```powershell
pwsh -NoProfile -File scripts/build.ps1 -Install -E2E
./dist/askbox.exe -doctor
```

初回の依存取得が済んでいれば `-Install` は省けます。E2Eは `dist/check-*/` に専用DB、スクリーンショット、架空の通知を保存します。業務環境、Power Automate、SharePoint、実際のAI接続は不要です。

## 追加検査

Windows x64の検証機では、次の手順で画像と動画を含む試験を実行できます。メディア解析はサーバー側で動作し、質問者のPCには導入不要です。PDF画像の試験では pdftoppm をPATHに用意してください。

```powershell
./scripts/media.ps1
node web/media.mjs
$env:ASKBOX_MEDIA_TEST = '1'
$env:ASKBOX_LOAD_TEST = '1'
./scripts/build.ps1 -E2E -Output dist/askbox-eval.exe
./scripts/package.ps1 -Binary dist/askbox-eval.exe
```

Goの競合検査にはCGOと対応Cコンパイラが必要です。Linuxでは `go test -race -cover ./...`、`go vet ./...`、`golangci-lint run ./...` を実行します。WindowsでZig ccを使う場合は Windows SDK の synchronization.lib を外部リンクに含めます。SDKの疎通確認は `COPILOT_CLI_PATH` に実行ファイルの絶対パスを設定し、`ASKBOX_TEST_COPILOT=1` で `go test ./internal/investigation -run TestCopilotRuntime -count=1` を実行します。モデルへの質問は送信しません。

## 設定

`config.local.example.yaml` を参考に手元の `config.yaml` を作り、`./dist/askbox.exe -config config.yaml` で起動できます。ファイル出力先は既存のフォルダを指定します。環境変数 `ASKBOX_DATA`、`ASKBOX_LISTEN`、`ASKBOX_NOTIFICATIONS`、`ASKBOX_CERT`、`ASKBOX_KEY`、`ASKBOX_ALLOW_LAN_HTTP` が優先されます。実行ファイル単体ではWindowsのProgramData配下を使います。

ローカルGit検索は `sources` に信頼済みのテスト用リポジトリと版を指定して再起動します。未解決の質問を回答担当者が開き「ローカルのコードを検索」を押すと、質問文から抽出した語をコミット済みファイルから探します。初期設定では外部リポジトリとAIに接続しません。設定例の optional を true にした候補は管理者が「調査対象の同期」で登録するまで検索・同期とも停止します。

## 開発版の使い方

- [質問から解決まで](manual/docs/intro.md)・[承認とバックアップ](manual/docs/how-to.md)・[接続設定](manual/docs/reference.md)・[権限と通知](manual/docs/explanation.md)
- Docusaurus版は `npm --prefix manual ci --ignore-scripts`、`npm --prefix manual run build` の順で作成します。
- `scripts/package.ps1 -Binary dist/askbox-eval.exe` でWindows ZIPとSHA256を生成します。配布ZIPでは展開先で `scripts/local.ps1` を使います。
- サービス登録は管理者用の `scripts/service.ps1 -Action Install -Config C:\Askbox\config.yaml` を使います。実行者はLocalServiceです。実行ファイルと設定に読み取り、データと通知フォルダに書き込みを許し、設定内のパスは絶対パスにします。起動と停止は Start / Stop、解除は Remove。通常ユーザーの同期フォルダにはアクセスできないことがあります。サービス登録、異常終了後の再起動と更新はGitHubのWindowsランナーで試験します。社内端末の再起動と同期は[導入時の確認](design/site-check.md)を参照してください。
- `scripts/update.ps1 -Archive <ZIP> -ExpectedSha256 <信頼できるSHA256> -Destination <新規フォルダ>` は検証・展開・依存診断まで実施します。サービスを切り替える場合だけ `-Activate -Config <稼働中のYAML> -Origin <稼働中のURL>` を加えます。バックアップ機能を持つ旧版、絶対パス設定、サービスに適切な権限を与えた保護済みの配置先が前提です。停止中に退避して新しい領域へ復元し、切替前後に /healthz の応答を検査し、切替後の起動・応答確認失敗時は旧サービスのコマンドに戻します。セッション、購読、受け取りコード、未送信通知、実行中の調査は引き継がないため、先に滞留を解消し、メンテナンス中は利用者の接続を止めてください。

[追加調査・権限・品質指標](manual/docs/reference.md)・[バックアップの設定と復元](manual/docs/how-to.md)・[Windows認証プロキシの条件](design/security.md)

[設計](design/README.md)・[実装計画](design/implementation-plan.md)・[通知の検証境界](design/notifications.md)・[UI試作](web/prototype/index.html)
