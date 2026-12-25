# 通知設計

優先順は開発者の新着検知、質問者の回答確認。両方ともAskboxのタブを閉じた状態で受け取れる経路を製品に用意する。専用クライアントは配布しない。一般利用者のアドレス入力は既定で無効とし、入力欄を表示せず、APIでも収集しない。メール経路は初期設定に含めない。

## 宛先とイベント

| 対象 | 通知する出来事 |
|---|---|
| 対応権限がある開発者 | 新着、承認待ち、引き継ぎ、補足、調査失敗 |
| 担当者 | 解決、再オープン |
| 質問者 | 確認依頼、案内の公開、正式回答 |
| 管理者 | サービス異常、通知出力失敗、滞留 |

自動調査の開始・途中経過は画面で表示する。イベント種別ごとの有効化、連続通知の集約、未読件数を提供する。

## 導入先で試す構成

現行のローカル出力は[通知JSONのスキーマ](examples/notification.schema.json)に示す7種類。同期側では拡張子が .json のファイルだけを処理し、作成途中の .part は除外する。既定でメールアドレスや宛先は含めない。

1. サーバーPCで専用のSharePointライブラリまたはOneDriveフォルダを同期する。通知用の空フォルダに限ってサービス実行主体の書き込みとフロー所有者の読み取りを確認する。
2. Askboxが通知イベントごとに一意のファイルを作成する。例は [サンプル](examples/question-created.json) を参照。名前はイベントIDに固定し、書きかけを読ませない。同期時の作成・移動の扱いを実機確認する。
3. Power Automateでファイル作成を検知し、内容を取得、スキーマとイベント種別を検証。処理済みIDは除外し、フロー側で固定した許可済みのTeams宛先に投稿する。URLは信頼済みのAskbox基点と数値の質問IDから組み立てる。アクセス権はリンク先で再検証する。
4. 成功を記録した後に処理ファイルを片付ける。投稿失敗時は再試行または保留し、成否不明時には履歴と照合する。通知ファイルの削除だけを成功の根拠にしない。

Microsoftの[SharePointからTeamsへの例](https://learn.microsoft.com/en-us/power-automate/teams/send-a-message-in-teams)と[OneDriveのトリガー制約](https://learn.microsoft.com/en-us/connectors/onedriveforbusiness/)を参照。開発者ごとに権限が異なる場合は宛先を分ける。全員に閲覧権限がないチャネルへの質問情報の投稿は禁止。同期フォルダに質問本文、件名、氏名、メール、資料、調査結果、管理トークンを出力しない。

## 到達状態

- 出力待ち、出力済み、出力失敗、滞留を管理画面で区別する。Windows再起動後の未サインイン、同期一時停止、ネットワーク断を試す。Askboxの業務処理は継続する。
- Teamsへの投稿成功はPower Automateの実行結果で確認する。確認情報を受け取らない構成ではAskbox上の外部配信結果は不明。アプリ内既読は利用者の閲覧時にのみ更新する。
- サービス自体の停止中に同じサービスから即時通知はできない。停止の即時検知には独立した監視が必要。

## 質問者の経路と制約

全環境でSSEと永続未読一覧を提供する。信頼されたHTTPS、通知許可、ブラウザのPushサービスへの接続がそろう場合、Web Pushを利用可能にする。購読先と質問の管理権限を分離し、購読解除・期限切れ・権限失効を処理する。[Push API](https://developer.mozilla.org/en-US/docs/Web/API/Push_API)・[安全なコンテキスト](https://developer.mozilla.org/en-US/docs/Web/Security/Defenses/Secure_Contexts)を参照。

LAN内HTTPだけで宛先も未登録なら、質問者がタブを閉じた後の個別通知は未達。開発者チームへの投稿で代替済みとは扱わない。組織が許可した場合は汎用Webhookも使える。[Outlookコネクタ](https://learn.microsoft.com/en-us/connectors/office365/)を組織側で利用できる場合に限り、任意メール経路を検討する。宛先の取得・保存・削除と外部送信の許可を先に確認する。

同期利用の見込みはあるが、実際の同期、フロー作成権限、Teams宛先、DLP、遅延、重複は未検証。手順書・スキーマ・可能なら配布可能なフローテンプレートを製品に含める。

## OneDrive連携の試験用テンプレート

[フロー定義](examples/teams-flow.json)では専用フォルダに新規作成されたJSONだけを検証し、Teams投稿成功後にイベントIDだけを含む同名の `.ack` を書き戻す。Askboxが約1分ごとに照合する。同期フォルダに書き込める人は成功報告を作れるため、宛先と権限を限定する。成功報告は既読を意味しない。投稿後に書き戻しが失敗すると結果不明になる。

接続情報を確保するため、導入先でOneDrive for BusinessとTeamsを接続した使い捨ての**単一フロー**を非ソリューションZIPとしてエクスポートする。元の業務フローを上書きしない。次のコマンドで定義を差し替えた別ZIPを作る。

```powershell
python scripts/teams-flow.py --base template.zip --output askbox-flow.zip --folder-id FOLDER --folder-path /Askbox --team-id TEAM --channel-id CHANNEL --askbox-url https://askbox.example.invalid
```

新規としてインポートし、接続、保存先、JSONのファイル名ヘッダー、宛先、実際の権限を点検する。OneDrive内での移動では新規作成が検知されない場合がある。同期経路、重複投稿、再処理、遅延を実データ導入前にテストする。テナントでのインポートは未検証。SharePointの場合はその環境でトリガーと書き戻しを置き換える。

[OneDrive for Business コネクタ](https://learn.microsoft.com/en-us/connectors/onedriveforbusiness/)と[Teams コネクタ](https://learn.microsoft.com/en-us/connectors/teams/)のパラメーターを参照。

別プロセスで `scripts/monitor.ps1 -Origin http://127.0.0.1:8080 -Directory <監視専用フォルダ>` を実行すると、HTTPとDBの応答状態が変わるたびに askbox-health.json を更新する。監視先はイベント出力先と分ける。ホスト停止も監視する場合は別のPCで実行する。
