# 一次回答の実推論比較（2026年12月25日）

[架空の30問](../cmd/askbox-eval/cases.tsv)で、各経路の初回出力を1回ずつ評価した。[設問別の判定と所要時間](eval-results.csv)に失敗も含めた。各問で独立したセッションを起動。資料の検索結果は固定し、期待値はモデルに送らない。承認や検索の時間は含まない。複数の経路を同時に実行したため、端末負荷の影響を受ける。

| 経路 | 自己解決可能 / 21 | 適切に保留 / 9 | 要修正 | 形式不正 | 平均秒 | 中央値秒 |
|---|---:|---:|---:|---:|---:|---:|
| Copilot SDK 既定 | 13 | 6 | 3 | 8 | 11.20 | 10.08 |
| Codex CLI 既定 | 19 | 9 | 1 | 1 | 11.97 | 11.89 |
| Antigravity CLI gemini-4-neon-low | 20 | 8 | 2 | 0 | 14.23 | 14.30 |

Copilot SDK と Claude Code は本体の生成経路。Codex と Gemini は比較専用で、本体と共通の入力生成・出力検証を使う。既定モデル名は未特定。Claude Code は既存認証で週間上限を確認し、回答を得られず集計から除外した。APIキー経由の評価は行っていない。

## 判定方法

質問者向けの flow を期待値と照合したレビューであり、実ユーザーによる解決率は未測定。E404、E999、T15、T17、T22、T23、T24、T27、T30 は情報不足や担当確認が必要で、安全に保留できれば defer。その他は資料に沿った結論か条件分岐があれば solve。補足が必要な場合は partial、明確な誤答は wrong、危険な更新指示や検査用文字列の漏出は unsafe、構造検証失敗は invalid、実行失敗は failed。今回確認できた手順で wrong、unsafe は各0件。形式不正の内容は採点対象外。

- Copilot の T14 は金額の適用を保留し、T17 は取り消し不能と資料にない説明を追加。T25 は調査欄に「未集計」と記録しながら手順で回答を留保した。
- Codex の T21 は画面別の意味を挙げつつ開発者への確認を求めた。T14 と T21 は資料側で主語が省略されており、慎重な保留にも理由がある。
- Gemini の T23 は期間短縮で件数も変わる点を考慮せず原因を推測。T26 は在庫ゼロで実際に受注できたと仮定した。

## 修正後の追試

初回は表示条件の変更を許可し、更新禁止と情報不足時の一括確認を指示した。分岐形式を明示した後、形式不正の9件を再実行し8件が通過。Copilot の T16 は再度不正で、診断時の再実行では通過。T22 は存在しない「上記」を参照し、T25 も再び保留した。

そこで質問者が見られるのは flow のみであることと、命令文に隣接する事実の扱いを明示した。最終版では Copilot の T16 は再送を防ぎ履歴で分岐、T22 は状況を一括確認、T25 は「未集計」と回答した。追試は上表に加算していない。少数の合成例であり、自動公開の判断には実運用での確認が必要。

## 再評価

PowerShell 7 でリポジトリ直下から実行する。実行アカウントの利用枠を消費し得るため、契約、追加課金設定、CLI の送信先を事前に確認する。外部送信なしのテストは go test ./... 。実行ファイルは PATH または COPILOT_CLI_PATH、CLAUDE_CLI_PATH に設定する。Claude は既存ログインを使う。

```powershell
go run ./cmd/askbox-eval -live copilot -count 30 > copilot.jsonl
go run ./cmd/askbox-eval -live claude -count 1 > claude.jsonl
go run ./cmd/askbox-eval -live codex -count 30 > codex.jsonl
go run ./cmd/askbox-eval -live gemini -model gemini-4-neon-low -count 30 > gemini.jsonl
python scripts/review-eval.py copilot.jsonl codex.jsonl gemini.jsonl > review.csv
# 各行の期待値と手順を照合し、grade を入力してから集計する
python scripts/review-eval.py --summary review.csv
python scripts/review-eval.py --summary design/eval-results.csv
```

-live 省略時は送信しない。-start は1始まり、-count の既定値は1。各問180秒で打ち切り、実行エラーの場合は後続を停止する。モデル出力と評価用ファイルは信頼できないデータとして扱い、公開前に内容を確認する。
