# 設定リファレンス

sources の optional を true にしたリポジトリは「開発者設定」から管理者が登録するまで停止します。GitHub同期は直近のIssue・PR、コメント、リリースを各300件まで取得します。直近のPRは上限5件で、それぞれ差分とレビュー本文を各100件まで取得します。同期履歴は直近20回を表示します。取得結果が16MiBの本文予算を超えた場合やAPI失敗時は前回のデータを保持します。Gitの指定先にはリポジトリ直下を指定します。通常の教材・手順書のフォルダは folder を true にします。

管理画面では担当者への限定、保存期間、自動案内の段階を設定できます。段階0はAI停止、1は手動承認、2は承認済みガイドの再利用、3は指定した表示項目に関する定型の確認、4は管理者が指定した追加案内です。AIの自由記述は全段階で承認を要します。自動削除は初期状態では停止しています。設定後は起動時と毎時に処理し、対象の添付を消す際に対象質問の調査履歴も削除します。

`-config` でYAMLを指定します。相対パスの基準はプロセスの作業ディレクトリです。サービス運用では絶対パスを使います。

| キー | 用途 |
|---|---|
| listen / data | 待ち受け先と永続化先。環境変数は ASKBOX_LISTEN / ASKBOX_DATA |
| cert / key | TLS証明書と秘密鍵。両方を指定 |
| notifications | 開発者向けイベントの出力先。既存の専用フォルダを用意 |
| sources | ローカルGitは name, directory, revision。GitHubは name, repository（組織/リポジトリ）, revision, api, origin。同期は code_minutes, metadata_minutes |
| ai | provider は off, copilot, claude, openai, azure, local。model, endpoint と allow_question, allow_code, allow_extracts を個別指定 |
| workers | 調査の並列数。1〜8、標準2。動画は同時1本 |
| scanner | 承認済みスキャナの実行ファイルの絶対パス。引数は添付の絶対パス1個。終了コード0のときだけ受け付けます。90秒で中断 |
| channels | push_hosts は許可する配信先ホスト名の配列。push_contact は管理連絡先 |

自動案内の「業務システム別の上限」には、本文に含まれる識別語と許可する段階を入力します。複数一致なら最も低い上限を適用します。条件を1件以上登録すると未分類は段階0になります。閲覧範囲は管理者が設定する担当限定モードと割り当てで制御します。

互換APIの max_tokens は1回の生成上限です。report_usage を有効にするとストリーミングの利用量を要求し、返されたトークン数を開発者に表示します。対応しないエンドポイントでは無効にします。氏名・部署欄と一致する文字列は本文、指示と抽出内容で置換されます。その他の識別情報は残り得ます。外部送信の可否は資料の取り扱い規則に従って設定します。

GitHub読取は ASKBOX_GITHUB_TOKEN、作成は allow_issue と ASKBOX_ISSUE_TOKEN が必要です。AIの互換APIには ASKBOX_AI_KEY を使います。Copilotは COPILOT_CLI_PATH を設定します。

`-push-keys` で発行した ASKBOX_PUSH_PUBLIC と ASKBOX_PUSH_PRIVATE をホストで保護してください。HTTPS環境で利用者が「自分の質問」から購読します。一般利用者のメールアドレスは収集しません。ASKBOX_WEBHOOK を設定すると開発者向けイベントを指定先へHTTPSで送ります。
