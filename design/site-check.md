# 導入時の確認

最初は架空の質問1件、担当者1人、質問者1人、権限外のブラウザ1つで確認する。利用しない連携の試験は省略できる。

1. 共有PCを再起動し、別PCから /healthz が 204 と X-Askbox-Health の ready を返すか確認する。手動ログインの前後で、サービスのデータ書込、同期、採用したAIとリポジトリの認証が使えるか記録する。個人のログインとLocalServiceの認証は別。復元先にもサービスの書込権限が必要。
2. 権限を限定した試験資料にだけ載せたエラー番号を添付して非公開で投稿する。担当者が根拠を確認でき、別のブラウザで本文・添付・通知を閲覧できないことを確認する。社内スキャナを使う場合はここで確認する。
3. 共有通知を使う場合は、全件の閲覧権限がある試験宛先に限定し、同期フォルダからPower Automateを経てTeamsで新着を確認する。同期停止と再開後も重複しないか、成功報告が戻るか確認する。担当限定モードでは共有通知を抑制するためアプリ内で確認する。
4. 質問者の端末で信頼されたHTTPSと通知許可を確認し、Askboxタブを閉じる。担当者が回答し通知から再訪して採択する。HTTPだけの別PCでタブを閉じた場合はWeb Pushを前提にできない。端末側で非対応なら未読一覧を使い、個別通知の要件は未達として記録する。
5. 正式導入前に別の隔離先で退避と復元を1回行う。設定・秘密の保全、閲覧制限、添付、削除済み情報の扱いを確認する。

## 開発環境での再試験

- Windowsでは ASKBOX_E2E_BINARY にビルドしたexeの絶対パスを設定する。python scripts/test-load.py は一時DBに600件を投稿し、150並列取得と既定300秒の反復取得、停止検出を試す。ASKBOX_LOAD_SECONDS で延長できる。
- ASKBOX_TEST_PUBLIC_MIRROR=1 で go test ./internal/investigation -run TestAskboxPublicMirror -count=1 を実行すると公開リポジトリを読み取る。ASKBOX_GITHUB_TOKEN を使用する場合は読み取り権限で実行する。Issueは作成しない。
- ASKBOX_LIVE_EDGE=1 と ASKBOX_TEST_PUSH_HOST に試験用の正確な通知ホストを設定して node web/push-live.mjs を実行する。Edgeの一時プロファイルで通知を許可し、実配信を行う。端末により通知ホストは変わる。ブラウザ全体の終了や社内プロキシ経由の可否は別途確認する。
- 配布ZIPの作成後、scripts/test-update.ps1 -Fixture check-作成済みID -Binary dist/askbox.exe で起動失敗、応答不良、成功を模擬する。実サービス試験は使い捨てのGitHubホスト型Windowsランナーに限定する。
