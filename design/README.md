# Askbox 設計書

初期仕様と第1〜8.6ラウンドの合意を統合した実装基準。製品の実装状況は[ロードマップ](roadmap.md)で管理する。[操作用プロトタイプ](../web/prototype/index.html)はサンプルデータで画面を比較するための資料。製品の認証・保存・調査・通知を検証するものではない。

| 読みたい内容 | 参照先 |
|---|---|
| 目的と完成条件 | [要件](requirements.md)・[用語](../GLOSSARY.md) |
| 構成とデータの境界 | [アーキテクチャ](architecture.md)・[業務モデル](domain-model.md) |
| 検索から自己解決まで | [一次調査](investigation.md)・[解決フロー](resolution-flow.md)・[画面仕様](ui-ux.md) |
| 誰に何を見せるか | [権限と情報管理](security.md)・[通知](notifications.md) |
| 配備と評価 | [運用](operations.md)・[品質基準](testing.md) |
| 判断の背景 | [本人識別](decisions/0001-question-access.md)・[通知の連携境界](decisions/0002-notifications.md) |

設計書中の「案」は試験前の候補値。特に社内サービスの利用可否や推論時間には実測・実機検証が必要。利用者向け製品マニュアルは `docs/` に分ける。
