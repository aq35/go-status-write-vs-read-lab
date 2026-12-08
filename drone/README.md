# drone: 自律型ドローンの戦術・行動・表情制御

4 つの直交軸を独立したモジュールで管理し、中央の調停器（`arbiter.Arbitrate`）が
スナップショットから最終的な制御指令 `ControlOutput` を決める実装です。

```bash
go test ./drone/...
```

```bash
go run ./cmd/drone-sim
```

## 構成と依存の向き

```
drone/
├── fsm/          宣言的ステートマシン（From × Event × Guard → To、拡張データは Assign）
├── action/       ① 行動モード  SEARCH / COMBAT / RETURN
├── positioning/  ② 移動        FOLLOW / HOLD / GO_HOME + {targetId, offset}
├── stealth/      ③ 隠密        NORMAL / STEALTH
├── health/       ④ 健全性      バッテリー NORMAL / LOW / CRITICAL + 故障の集合
├── arbiter/      調停器（純粋関数）と優先度ルール表
├── drone.go      4 軸を束ね、変化のたびに調停して購読者へ通知（判定のみ、副作用なし）
└── output/       副作用層: FlightController / WeaponController / FaceDisplayController とモック
```

```
output ──→ drone ──→ arbiter ──→ action / positioning / stealth / health ──→ fsm
（副作用）  （束ねる）  （判断）       （4 つの軸。互いに import しない）
```

4 つの軸は別パッケージなので、ある軸が別の軸の内部状態を参照・変更するコードは**コンパイルが通りません**。
軸をまたぐ判断（「戦闘中かつ武装故障なら撤退」など）はすべて調停器のルール表に集まっています。

## 調停の仕組み: チャンネルごとに最も強いルールが決める

`ControlOutput` は 5 つのチャンネル（行動・経路・速度・武装・表情）に分かれています。
各ルールは自分が決めたいチャンネルだけを主張し（`Claim`）、チャンネルごとに成立しているうちで最も強い（Tier が小さい）ルールの値が採用されます。

| Tier | ルール | 行動 | 経路 | 速度 | 武装 | 表情 |
|---|---|---|---|---|---|---|
| 1 生存 | `MOTOR_FAULT` / バッテリー `CRITICAL` | EMERGENCY | EMERGENCY_LAND | LANDING | SAFE | CRITICAL_ERROR |
| 2 撤退 | バッテリー `LOW` / 戦闘中の `WEAPON_FAULT` | RETURN | GO_HOME → USER | — | SAFE | TIRED_WARNING |
| 3 隠密 | `STEALTH` | — | — | SILENT | — | LED_OFF |
| 4 戦術 | 設定された行動モード + ポジショニング | 設定どおり | 設定どおり | NORMAL | 戦術表 | 戦術表 |
| 予備 | どのルールも決めなかったチャンネル | 設定どおり | HOLD | NORMAL | SAFE | NEUTRAL |

「—」はそのルールが関与しないチャンネルです。これによって次のふるまいが、条件分岐を書かずに表の組み合わせから決まります。

- **隠密中の戦闘**: 隠密は速度と表情しか主張しないので、戦闘・追尾・迎撃は維持され、速度制限と消灯だけが上乗せされる。
- **隠密中の撤退**: 撤退は速度を主張しないので、**静音のまま帰還**する。表情は撤退（Tier 2）が隠密（Tier 3）より強いので TIRED_WARNING。
- **緊急着陸**: 生存ルールが全チャンネルを主張するので、隠密も含めて他のすべてが無視される。

`ControlOutput.Source` に各チャンネルを決めたルール名が入るので、「なぜこの指令になったか」を後から説明できます。

## 「上書き」は出力だけで、軸の状態は変えない

撤退や緊急着陸は `ControlOutput` を上書きするだけで、行動モード軸は `COMBAT`、移動軸は `FOLLOW USER REAR` のまま残ります（設定 = 意図、出力 = 実際の動作）。
そのため、原因（故障・バッテリー）が解消すると、**戻す処理を書かなくても**一段弱いルールの出力に自動で戻ります。シナリオ C-3 はこの性質で成り立っています。

## シナリオの実行結果（`go run ./cmd/drone-sim`）

| 手順 | 4軸の設定（行動 / 移動 / 隠密 / 電池 / 故障） | 出力: 行動 | 飛行 | 武装 | 表情 | 決めたルール（経路 / 速度 / 表情） |
|---|---|---|---|---|---|---|
| 初期状態 | SEARCH / HOLD / NORMAL / NORMAL / なし | SEARCH | HOLD, NORMAL | SAFE (攻撃許可=false) | SEARCH_FACE (LED=ON) | tactics / tactics / tactics |
| A: 戦闘 + USER の後方を追尾 | COMBAT / FOLLOW USER REAR / NORMAL / NORMAL / なし | COMBAT | FOLLOW USER REAR, NORMAL | INTERCEPT (攻撃許可=true) | COMBAT_FACE (LED=ON) | tactics / tactics / tactics |
| B: 隠密 ON | COMBAT / FOLLOW USER REAR / STEALTH / NORMAL / なし | COMBAT | FOLLOW USER REAR, SILENT | INTERCEPT (攻撃許可=true) | LED_OFF (LED=OFF) | tactics / stealth / stealth |
| C-1: バッテリー低下 (15%) | COMBAT / FOLLOW USER REAR / STEALTH / LOW / なし | RETURN | GO_HOME USER, SILENT | SAFE (攻撃許可=false) | TIRED_WARNING (LED=ON) | retreat:BATTERY_LOW / stealth / retreat:BATTERY_LOW |
| C-2: モーター故障が重複 | COMBAT / FOLLOW USER REAR / STEALTH / LOW / MOTOR_FAULT | EMERGENCY | EMERGENCY_LAND, LANDING | SAFE (攻撃許可=false) | CRITICAL_ERROR (LED=ON) | survival:MOTOR_FAULT / survival:MOTOR_FAULT / survival:MOTOR_FAULT |
| C-3: モーター故障が復旧 | COMBAT / FOLLOW USER REAR / STEALTH / LOW / なし | RETURN | GO_HOME USER, SILENT | SAFE (攻撃許可=false) | TIRED_WARNING (LED=ON) | retreat:BATTERY_LOW / stealth / retreat:BATTERY_LOW |

テスト（`drone/scenario_test.go`）では、各手順の出力に加えて、3 つのコントローラー（モック）に届いた指令の履歴と、4 軸の設定が上書き後も変わっていないことも検証しています。

## 拡張のしかた（`TestExtension_NewFaultRuleAndNewTactic`）

既存パッケージを変更せずに、次のものを追加できます。

```go
// 新しい戦術（行動モード）: 遷移テーブルに行を足し、戦術表に 1 行足す
transitions := append(slices.Clone(action.Transitions),
	action.Transition{From: []action.Mode{action.Search}, Event: "START_PATROL", To: "PATROL"})
tactics := arbiter.DefaultTactics()
tactics["PATROL"] = arbiter.Tactic{Weapon: arbiter.WeaponSafe, Face: "PATROL_FACE"}

// 新しい故障パターン: ルールを 1 行足す（主張したいチャンネルだけを書く）
sensor := arbiter.Rule{Name: "degraded:SENSOR_FAULT", Tier: 2, When: arbiter.HasFault(health.SensorFault),
	Claim: func(arbiter.Snapshot) arbiter.Claim { /* 経路を HOLD に */ }}

d := drone.New(drone.Options{Rules: append(arbiter.RulesWith(tactics), sensor), ActionTransitions: transitions})
```

| 追加したいもの | 変更する場所 |
|---|---|
| 新しい故障パターン | ルールを 1 行（パッケージ外から可能） |
| 優先度の入れ替え | ルールの Tier |
| 新しい戦術 | 行動モードの遷移テーブル + 戦術表に 1 行 |
| 新しい出力チャンネル（例: 通信の無線封止） | `Claim` / `ControlOutput` にフィールド、`Arbitrate` に `take` 1 行、`output` にコントローラー |
| 新しい出力先（例: ログ記録） | `output` 側に購読者を足すだけ（判定ロジックは変更なし） |

## 設計上の判断（仕様にないため決めたこと）

- **`SENSOR_FAULT` の標準ルールは定義していません。** 仕様に挙動の指定がないため、拡張テストで追加例として扱っています。
- **撤退中の速度**: 撤退ルールは速度を主張しないので、隠密中は静音のまま帰還します。撤退時は全速で戻すべきなら、`Retreat` に `Speed: SpeedNormal` を足すだけです。
- **撤退中の表情**: 仕様の優先度（2 > 3）どおり、隠密中でも TIRED_WARNING を表示します（LED が点く）。隠密を守るべきなら、隠密ルールの表情だけを Tier 2 より強くする別ルールに分けられます。
- **戦術表にない行動モード**: 武装は SAFE、表情は NEUTRAL に倒れます（安全側の予備値）。
