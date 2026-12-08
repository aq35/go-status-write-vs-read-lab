# go-status-write-vs-read-lab
「Write時にステータスを1カラムに書き込んでおく（状態保存型）」vs「Read時に複数の事実・条件から動的に組み立てる（状態導出型）」のトレードオフ比較

題材は EC サイトの注文（Order）。DB の代わりにインメモリのスライス（`[]Order`）をリポジトリとして使っています。

## 構成

| パス | 内容 |
|---|---|
| `write_status/` | 状態保存型。`Order.Status` を各処理が直接 `o.Status = "..."` で書き換える。期限切れはバッチが書き込む |
| `read_derived/` | 状態導出型。`Order` は日時の事実（`PaidAt` / `ShippedAt` / `DeliveredAt` / `CanceledAt`）だけを持ち、`GetStatus(now)` が毎回ステータスを計算する |
| `*/naive.go` | 素朴版（v1）。エッジケースを考える前の「よくある最初の実装」 |
| `*/guarded.go` | ガード付き版（v2）。エッジケースに対応したあとの実装 |
| `*/scenario_test.go` | エッジケースの再現テスト。素朴版は `_BUG` 付きのテスト名で「バグが起きること」を確認する |
| `cmd/compare` | 同じシナリオを 4 実装に流して比較表を出力する |

```bash
go test -v ./...
```

```bash
go run ./cmd/compare
```

## 実験結果（`go run ./cmd/compare` の出力）

| シナリオ | write_status 素朴 | write_status ガード | read_derived 素朴 | read_derived ガード |
|---|---|---|---|---|
| 1. 支払い直後に期限切れバッチが書き込む | Status=expired, PaidAt=nil | Status=paid | GetStatus=paid | GetStatus=paid |
| 2. 期限切れ後(バッチ未実行)の支払い | Status=paid | Status=pending_payment（拒否） | GetStatus=paid, 検出:[支払期限後に支払いが記録されている] | GetStatus=expired（拒否） |
| 3. キャンセル後の発送 | Status=shipped | Status=canceled（拒否） | GetStatus=canceled, 検出:[キャンセルと発送が両方記録されている] | GetStatus=canceled（拒否） |
| 4. 発送後のキャンセル | Status=canceled | Status=shipped（拒否） | GetStatus=canceled, 検出:[キャンセルと発送が両方記録されている] | GetStatus=shipped（拒否） |
| 5. 期限+5h・バッチ未実行時点の表示 | Status=pending_payment | Status=pending_payment | GetStatus=expired | GetStatus=expired |

シナリオ 1 の手順: 期限直前（deadline−1s）に決済が完了したが、その DB 反映が遅れ、バッチの対象抽出（deadline+1s）より後・バッチの書き込みより前に入った。

## 考察: Write 側の書きやすさとバグの起きやすさ

### 1. 素朴版のバグの「重さ」が違う

- **write_status**: 後から書いた値が前の値を消す。シナリオ 1 では、古いスナップショットの `Save` で **`PaidAt` まで消え、支払いの事実自体が失われる**。シナリオ 3・4 では `Status` と `CanceledAt` / `ShippedAt` が矛盾し、どちらが正しいか分からない。
- **read_derived**: 素朴版にもバグはある（期限後の支払いを受け付ける、キャンセル後に発送する）。ただし **事実を足すだけで消さない**ので、`Anomalies()` で後から検出できる。`GetStatus(過去時刻)` で「いつ何だったか」も再現できる。

### 2. エッジケースを足すときに触る場所の数

| 追加したいルール | write_status で必要な修正 | read_derived で必要な修正 |
|---|---|---|
| 支払い済みを期限切れにしない | バッチの書き込み直前に最新行を再チェック＋古いスナップショットで `Save` しない | 不要（Status を書くバッチがない） |
| 期限後の支払いを拒否 | `Pay` に期限判定を**重複して**書く（バッチ未実行の時間帯があるため）＋遷移表 | `Pay` に `require(pending_payment)` の 1 行。期限判定は `GetStatus` 内の 1 箇所 |
| キャンセル後の発送を拒否 | 遷移表＋`Ship` でチェック | `Ship` に `require(paid)` |
| 発送後のキャンセルを拒否 | 遷移表＋`Cancel` でチェック | `Cancel` に `require(pending_payment, paid)` |
| 期限を過ぎた瞬間に表示を expired にする | **書き込み側では解決不可**（バッチ頻度を上げるか、読み取り側でも期限判定 = 結局 read_derived 化） | 最初から満たしている |

write_status の弱点は「ステータスを決める知識が書き込み箇所の数だけ散らばる」こと。期限判定はバッチと `Pay` に重複し、遷移表は Status を書く全関数が守る必要がある。管理画面・返金処理などの書き込み箇所が 1 つ増えるたびに、ガードを忘れるリスクも 1 つ増える。

read_derived では各書き込み関数のガードが「`GetStatus(now)` が○○なら OK」という同じ形にそろう。ステータスの定義が `GetStatus` の 1 箇所にあるので、ガードと表示がずれない。

### 3. read_derived でも残る課題（公平のために）

- **ガード自体は必要**: 素朴版では不正な事実を記録できてしまう。「書き込み時の検証が不要になる」わけではなく、「検証の基準が 1 つにまとまる」だけ。
- **副作用のあるバッチは同じ競合を抱える**: 期限切れメール送信や在庫の引当解除などをするなら、抽出したあとに支払われる競合はやはり起こる。実行直前に `GetStatus` を見直す必要がある（`ListExpired` のコメント参照）。
- **事実どうしの優先順位を決める必要がある**: `CanceledAt` と `ShippedAt` が両方あるときに何を表示するかは `GetStatus` の `switch` の順で決まる。ここを誤るとすべての表示がずれる（ただし直すのも 1 箇所）。
- **Read 側のコスト**: `WHERE status = 'expired'` のようなインデックス検索ができず、条件式（`paid_at IS NULL AND deadline <= now() AND ...`）での検索や全件走査になる。一覧・集計の性能はこの実験の対象外で、次のステップで比較する候補。

## まとめ

| 観点 | write_status | read_derived |
|---|---|---|
| 素朴に書いたときのバグ | 事実が消える・矛盾が残る（検出困難） | 不正な事実が増える（検出可能） |
| エッジケース追加の手間 | 遷移表＋各書き込み箇所＋バッチの競合対策。期限判定が重複 | 各書き込み箇所に `require(...)` の 1 行 |
| 時間経過による状態変化 | バッチが走るまで反映されない | Read した瞬間に正しい |
| 過去時点の状態 | 再現不可（上書きされる） | `GetStatus(過去時刻)` で再現可 |
| 検索・集計 | Status にインデックスを張れて速い | 条件式での検索が必要 |
