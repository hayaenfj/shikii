[English](decision-ops-framework.md) · **日本語**

# 決定モデルの運用フレームワーク — 設計メモ

作成: 2026-10-16
状態: 構想の段階で、実装の前に書きました。(その後、実装しながら書き足しています。)

> 初めて読む人向けの、読み物としてのバージョンは[`why-shikii.ja.md`](why-shikii.ja.md)です。この文書は、数字と出典を残すための記録です。そのため、用語は説明せずに使います。

## 1. 一言で言うと

決定モデルを**業務に組み込み、運用し続ける**ための層です。決定モデルとは、Jev / d1-ultra / OpenJevのように、文を生成せず、typedな確率(型の決まった確率)だけを返すモデルです。
モデルの呼び出しには、他人が決めた形式（System One形式）をそのまま使います。自分たちが持つのは、**判定のライフサイクル**だけです。

```
定義 → 実行 → 記録 → ラベル収集 → 較正 → 契約テスト → 配備 → ドリフト監視
```

売りは「較正」と「ラベルの輪」です。モデルの読み出しの部分は作りません。

これは新しい設計です。既存のclaude-jev / had-scorer（§2.4）は、設計の根拠として踏まえるだけです。
コードは流用しません。

## 2. 背景

### 2.1 決定モデルとは

- 入力: `state`（テキスト / JSON / 画像）と、1つ以上の質問です。
- 出力: 質問ごとの確率分布です。生成するトークンは0で、forward passは1回です。
- 質問の型は3つです。各社・llama.cpp・OpenRouterは、同じ形（System One形式）に収束しました。
  - `noul`: 命題が真である確率pを返します。
  - `choice`: 選択肢ごとの確率と、分布の集中度を表すconfidence（`(p_max − 1/n)/(1 − 1/n)`）を返します。
  - `score`: 順序の付いたレベルごとの確率と、期待値`Σ(level × p)`を返します。期待値は、レベルとレベルの間の値も取ります。
- 作り方: LLMの最終位置のロジットから、選択肢のトークンだけを読んでsoftmaxにかけます（= 分類ヘッドの利用）。これに、蒸留SFTとキャリブレーション学習（TypeSafeはRLCDと呼ぶ）を組み合わせます。詳細は、どの会社も公開していません。

### 2.2 2026-10の時点で既にあるもの（作らないもの）

| 層 | 既にあるもの |
|---|---|
| ホストAPI | TypeSafe Jev、Liquid d1 / d1-ultra、OpenAI gpt-6-luna-decisions、Perplexity、Cloudflare Clef、Microsoft Decision-1 … |
| 共通の窓口 | OpenRouter Decisions API（`POST /api/alpha/decisions`、14モデル） |
| ローカル実行 | llama.cpp `/v1/systemone`（2026-10-02に追加）。既存のクライアントは、ベースURLを変えるだけで使える |
| オープンウェイト | Julia-1（144M）、Laya（421M）、Kev-4B（Apache 2.0）、lev、OpenJev（27B、日本語に対応、CC BY-NC）、Clef（27B、Apache 2.0） |
| 普通のGGUFで同じ仕組み | GitLuci/local-typed-decisions、allcodernet/llama.cpp-decide、NotXf1le/choosekit |

**結論: 「ロジットを読み出してtyped decisionを返す」部分は、既に商品になっています。ここには参入しません。**

### 2.3 どこも但し書きで済ませている穴（作るもの）

ベンダー・llama.cpp・OpenRouterの文書は、そろって次のことを書いています。

- 「確率は、あなたのデータで較正されていない」
- 「閾値は、モデルの間でも質問の間でも持ち越せない」
- 「confidenceは分布の集中度であり、正しさではない」

ただ、そう書くだけで、これを扱う道具は誰も出していません。

### 2.4 踏まえた既存の実装（参考であり、部品ではない）

このフレームワークは**新しく設計します**。claude-jevとhad-scorerのコードは流用しません。
設計の根拠にするのは、同じ構成が両方で別々に手で組まれていたという事実と、そこで得た教訓だけです。

| 要素 | claude-jev（Claude Codeのhook） | had-scorer（別のプロジェクトで、記録を自動でリンクするもの） |
|---|---|---|
| 質問の定義 | 5択のchoice。はい/いいえより当たることを12例で確かめた | yes/no。質問文は「同一の案件か」に固定 |
| stateの組み立て | 報告と差分を**必ず一緒に**渡す。文章だけでは判定しない | 2つの記録を、ラベル付きのテンプレートに並べる |
| 較正 | なし（Jevに任せる） | `σ((Δ−bias)/T)`。質問ごと・モデルごとに持つ。78ペアで当てた |
| 閾値 → 行動 | ≥0.75は自動 / 0.6〜0.75は確認 / <0.6は捨てる | ≥0.7はauto / ≥0.5はsuggest |
| 質問と定数の組の固定 | — | 契約テスト（プロンプトの逐語一致と、定数の境界4点） |
| 送ってよいかの統制 | taintedのセッションでは外部に送らない | ローカルのみ |
| 誤報の計測と撤退 | post-tool-useの判定を、「当たり0件」を理由に外した | ドメインに中立な質問文を、「境界の組と関連の組が逆転した」ため棄却した |

この表の各行が、そのまま部品になります。

had-scorerが残した教訓です。これらは、フレームワークが**構造で**防ぐべきものです。

1. 較正は質問ごとの専用です。similarityの較正をrelevanceに流用したら、ほぼすべてのクエリが0点になりました。
2. プロンプトと較正の定数は一対です。片方だけを変えると、何も知らせずに壊れます。
3. 較正では直せない失敗があります。質問文を変えたら、関連する組の下限がΔ=2.54から1.80に下がり、境界の組の1.82と逆転しました。
4. チャットテンプレートが合わないと、モデルの地力が問われる前に判定が壊れます。Qwenの`<think>`が第1トークンを占め、yes/noのロジットは残りかすになりました。
5. モデルを替えたら、必ず較正し直します。80Bのモデルに0.6Bの定数を当てたら、すべてが1.00になり、境界の例まで自動でリンクしました。

## 3. 範囲

### 3.1 所有するもの

- 判定の**仕様**です（宣言的に書く1つの単位）。
- **ランタイム**: 仕様とstateから、帯（act / ask / discard）を決めます。エンドポイントの切り替えと、送ってよいかの統制も受け持ちます。
- **記録**: すべての判定を、生の確率と一緒に残します。
- **ラベル収集**: 利用者の操作を、正解のラベルとして拾います。
- **較正**: ラベルから、(仕様, モデル)ごとに定数を当てます。指標はBrier / ECE / 信頼度図です。
- **契約テスト**: 仕様・定数・プロンプトの組を固定するテストを生成します。
- **ドリフト監視・撤退**: 当たりが落ちた判定に、warningを出します。

### 3.2 所有しないもの

- モデルの呼び出し形式は持ちません（System Oneに乗ります。独自の形式は作りません）。
- モデルの学習や微調整はしません。
- ロジットの読み出しは実装しません（llama.cpp / 各社のAPIに任せます）。
- 生成モデルの評価はしません（別の問題です）。

## 4. 判定の仕様（Decision Spec）

1判定 = 1ファイルです。ファイルの中では、モデルに依存しない部分（質問・state・閾値）と、モデルに依存する部分（較正）を分けて持ちます。
較正は`(spec の内容ハッシュ, モデル ID)`をキーにします。どちらかが変わると、その較正は無効になります。

```yaml
# .shikii/decisions/same-issue.yaml
id: same-issue
version: 1
type: noul                          # noul | choice | score

question: |
  Do these two bug reports describe the same underlying defect
  (one is a duplicate of the other, or both are symptoms of the same root cause)?
  Answer "no" if they merely concern the same screen, feature or technology.

state:
  template: |
    Report 1: {{ report1 }}

    Report 2: {{ report2 }}
  required: [report1, report2]       # 欠けていたら判定しない（文章だけで判定しない、の一般化）

policy:
  send_to: [local, hosted]           # local | hosted。tainted セッションは hosted を自動で外す
  pii: true                          # state に個人情報が入り得るか(true なら hosted に送らない)。既定なし。本文は常に手元に残る

thresholds:                          # 名前付き。確率の生値を業務コードに漏らさない
  act: 0.70                          # ≥ act  → 自動で実行
  ask: 0.50                          # ≥ ask  → 利用者に確認
                                     # < ask  → 捨てる

eval:
  labeled: testdata/same-issue-labeled.json   # (state, 正解) の組
  min_n: 20                                   # これ未満なら較正しない

calibration:                         # 較正コマンドが生成。手で書かない
  - model: ggml-org/Kev-4B-GGUF:Q4_K_M
    spec_hash: 39e5d9072ae0c8c2      # question + state.template + type のハッシュ
    method: platt
    bias: -0.404
    temperature: 0.874
    fitted_on: testdata/same-issue-labeled.json
    n: 32
    brier: 0.031
    ece: 0.095
    fitted_at: "2026-10-17"
```

`choice`と`score`の場合は、次のとおりです。

```yaml
type: choice
options:
  - id: change_request
    description: コードや設定の変更を求めている
  - id: question
    description: 説明や調査を求めていて、変更は求めていない
  - id: review
    description: 既存の差分の評価を求めている
  - id: operation
    description: コミット・配備・実行などの操作を求めている
  - id: other
    description: 上のどれでもない
# 順序バイアスは別コマンド `shikii bias` で測る(spec のフィールドにはしなかった)
```

```yaml
type: score
levels:                              # 2〜10。低い順
  - 無関係
  - 同じ機能
  - 関連あり
  - 強く関連
  - 同一の不具合
```

設計で決めたこと:

- **閾値は名前で持ちます**。業務コードは`band == act`を見て、0.7という値は見ません。
- **選択肢には説明を付けます**。ラベルだけだと、誤った振り分けが起きます（llama.cppのブログも、Julia-1で同じことを報告しています）。
- **requiredを欠いたstateは判定しません**。claude-jevの「報告と差分を必ず一緒に」を、仕様の規則に格上げしたものです。
- **較正ブロックは生成物です**。手で編集すると、契約テストが落ちます。

## 5. ランタイム

```
decide(spec, inputs) → Decision
```

```go
type Decision struct {
    SpecID     string
    SpecHash   string
    Model      string
    Endpoint   string            // どこに送ったか
    Raw        Distribution      // モデルが返した確率
    Calibrated Distribution      // 較正後。較正が無ければ Raw と同じで Calibrated=false
    Band       Band              // act | ask | discard | abstain
    Confidence float64           // choice/score のみ
    TraceID    string
    At         time.Time
}
```

動き方:

1. `inputs`に`required`の項目が欠けていれば、`abstain`にします（判定していないことを明示します）。
2. `policy.send_to`とセッションのtaintの状態から、エンドポイントを選びます。taintedで、localが無ければ`abstain`にします。
3. System One形式で送ります。ホストAPI / OpenRouter / llama.cppの違いは、ベースURLだけです。
4. `(spec_hash, model)`に一致する較正があれば、それを当てます。無ければ生の値で返し、`Calibrated=false`を立てます。
5. 帯を決めます。較正が無い判定では、**actを出しません**（askで止めます）。「較正されていない確率では自動で実行しない」を既定にします。
6. 記録に残します（§6）。

エンドポイントの差し替えは運用の話です。業務コードには触りません。
最初の具体例は、次の使い方です。claude-jevが今、提供元のサーバーで動くJevに送っている判定を、taintedのセッションの時だけ、llama.cppのKev-4Bに回します。

## 6. 記録とラベル

決定モデルの出力は型が決まっているので、**ラベルを安く集められます**。ここが、生成モデルの評価と決定的に違う点です。

記録する内容は、`Decision`全体と、inputsの本文とハッシュです。本文は常に残します。2026-10-17までは、`pii`で本文を残すか残さないかを分けていました。しかし、本文を残さないと、人が正解を付けられません。また、何が個人情報かを道具が判断する形にもなります。そのため、分けるのをやめました。`pii: true/false`が決めるのは、外に送ってよいかどうかだけです。

ラベルは、次の表のように拾います（利用者に「評価してください」とは言いません）。

| 操作 | ラベル |
|---|---|
| `ask`帯で利用者が選んだ答え | その答えが正解 |
| `act`を後で取り消した | モデルの答えは不正解 |
| `act`が取り消されずに、一定の期間が過ぎた | 正解（弱いラベル。重みを付けて扱う） |
| `discard`されたものを、利用者が手で実行した | 捨てたのは不正解 |

ラベルは`(spec_id, spec_hash, model, inputs_hash, raw, truth, weight, at)`の形で溜めます。
specが変わればhashも変わるので、古いラベルは自動で較正から外れます。

試作で足したこと(2026-10-16): `calibrate`は、ラベル付きファイルの各行をモデルに聞いてラベルを得ます。このラベルも、同じ形でstoreに残します
(`source: file`)。これで、以後の`check` / `drift`は、モデルを呼ばずに動きます。同じ入力(inputs_hash)は二重に数えないので、実行し直してもラベルは増えません。

試作で足したこと(2026-10-17、**正解の貯金と聞き直し**): 「文言を一語変えるたびに、人が判断し直すのか」という問いへの答えです。
ラベルのtruthは、文言にもモデルにも依りません（人が決めた事実です）。依るのはrawだけで、rawは取り直せます。そこで、次のようにしました。

- `policy.pii`を`true / false`にしました(必須で、既定はありません)。trueなら、`send_to`にhostedがあっても外には送りません(`PickEndpoint`が弾きます)。本文は、常に手元の記録とラベルに残します。聞き直しの材料にするためです。
- ラベルにも`inputs`を持たせました。ファイルから較正した正解には、記録が無いためです。
- `calibrate`は、今の(spec_hash, model)にラベルが無い入力について、storeにあるそのspecのすべてのラベル(古いハッシュや別のモデルのものも含む)から、入力ごとに最新のtruthを取ります。
  本文があれば、今の文言で今のモデルに聞き直し、`source: replay`のラベルにします。このラベルは保存されるので、以後のcheck / driftはオフラインで動きます。本文が無い場合、問い合わせ先が無い場合、正解が今のspecに無い場合は、それぞれ数えて理由を出します。
- `PutCalibration`は、同じモデルの古いハッシュの線を置き換えます。残しておくと、checkがstaleで落ち続けるためです(demoで見つけました)。

その結果、文言やモデルの変更は、「人の判断」ではなく「数分の計算」になりました。人が決めるのは、入力1件につき正解を1回だけです。
テストは次の5本です: 文言を変えた後に、人のラベル無しで線が引き直される / 本文が無いと、理由を言って失敗する / ファイル由来の正解も聞き直せる /
pii: trueはhostedに行かない / 同じモデルの古い線が置き換わる。どれも、実装の前に落ちることを確かめてからGREENにしました。demoの6b段で見られます。

## 7. 較正

```
shikii calibrate <spec> --model <id>
```

1. `eval.labeled`と、§6で溜まったラベルから、`spec_hash`と`model`が一致するものを集めます。
2. `n < eval.min_n`なら、較正しません（had-scorerの78ペアが、この下限の目安です）。
3. 方法は次のとおりです。
   - `noul`: Platt（bias, temperature）です。ラベルが増えたら、等張回帰も選べます。
   - `choice`: 温度を1つと、選択肢ごとのバイアスを当てます（vector scaling。試作では`method: vector`）。
     実機のKev-4Bで4件に当てたところ、`other`に−2.2、`change_request`に+2.3が付きました。
     「短いstateではotherに逃げる」癖が、そのままbiasに出ています。位置バイアスを順列で切り分ける処理は、まだ実装していません。
   - `score`: 温度を1つと、レベルごとのバイアスを当てます。期待値は、較正後の分布で計算し直します。
4. 出すものは次のとおりです。
   - 定数（specの`calibration`ブロックに書き戻します）
   - Brier、ECE、信頼度図（確信度 vs 正答率。d1-ultraが出しているグラフと同じものです）
   - `thresholds.act` / `ask`でのprecision / recall
   - **較正では直せない失敗の検出**: 確率が答えを見分けていない時は、定数を出さずに「質問文を変えろ」と言います。見分けていない時とは、AUCの95%区間が0.5に届く時です(選ぶ問いでは、一番上の答えの確率と、それが合っていたかで測ります)。0.10からは、重なりがあるだけでは、線を引かない理由にしません。重なりとは、正例の下限が負例の上限より下にあることです(had-scorerのΔ=1.80 vs 1.82のような例)。本物のモデルの答えは必ずどこかで重なり、線はactの精度が守るからです。重なる例は今も一覧に出します。ただし、重みが1未満の弱いラベル（境界の例や、「取り消されなかっただけ」のものなど）は、一覧に入れません。
   - **identityとの比較**: platt / vectorは、in-sampleでは甘く見えます。そのため、5-fold CVで測ります。生の分布のまま（identity）でactを満たし、Brierでも劣らなければ、identityを選びます。
     古い題材では、Kev-4Bのnoulはraw Brierが0.046で、plattはCVで悪化したので、identityでした。差し替えた後のsame-issue / same-inquiryでは、plattがわずかに勝ちます(0.038→0.035、0.030→0.020)。較正が要るかどうかは、(質問, モデル)ごとに決まります。
5. 契約テストを生成します（§8）。

### 7.1 較正が要るモデルと、検証が要るモデル

モデルは2種類に分かれます。実機で確かめました(2026-10-16。提供元のサーバーで動くjev-1.13.0にprompt-intentを投げました)。

```
raw: {"change_request":1,"operation":0,"other":0,"question":0,"review":0}
```

JevはRLCDで較正済みなので、確率が**端まで振り切れます**。ロジットにすると、`Logit(1.0)`はクランプされて約±13.8になります。
そのため、Plattに入れるΔがほぼ2つの値に潰れます。bias/Tを当てる余地はありません。

| 種類 | 例 | 出力の形 | やること |
|---|---|---|---|
| 較正が要る | 普通のGGUF（実例: Bonsai 2 27BをBonJevで読んだもの。same-issueで生のBrierが0.049 → Plattで0.019、2026-10-17）、小型の決定モデルの生の出力 | 中間の確率が出る | Platt / 等張回帰を当てる(§7の本文) |
| 検証が要る | 提供元のサーバーで動くJev / d1など、較正済みを謳うモデル | ほぼ0か1 | 「1.0と言った時の正答率」を測り、**actを許してよいか**を決める |

後者のモデルでは、`calibrate`は定数を出さず、閾値ごとのprecision / recallと信頼度図だけを出します(`verify`に当たる処理です)。
actを許すかどうかは、その正答率が`thresholds.act`以上であることを根拠に決めます。この時、specに書く較正ブロックは
`method: identity`です。定数は無く、検証済みであることを示す値です。キーは同じく`(spec_hash, model)`です。

### 7.2 較正で直るものと、文言で直すもの(実測)

Kev-4Bに、prompt-intent(5択)を62件で聞きました(2026-10-16)。問いは英語と日本語が混ざっていて、ラベルは自分たちで付けました。

| | v1(選択肢の説明が短い) | v2(説明を具体的にし、otherを「依頼ではないもの」に限った) |
|---|---|---|
| top-1正答率(生) | 0.682 | **0.903** |
| precision@act / recall@act(生) | 1.000 / 0.156 | 1.000 / **0.732** |
| 誤りの行き先 | 21件中19件が`other` | `other`への誤りは0件 |

v1の誤りは**順位の誤り**です(正解より`other`が上に来ています)。この誤りはbiasで押し戻せます。
しかし、そのbiasは「`other`を常に下げる」ので、本当にotherである入力まで巻き込みます。文言を直すと、誤りそのものが消えます。

規則: **混同表で1つの選択肢に誤りが集まっていたら、較正の前に文言を直します。** 較正を使うのは、
「順位は正しいが、確信が足りない」場合だけです(v2のrecall 0.732の残り)。

較正のキーは`(spec_hash, model)`です。これで、次のことが**構造的に**起きなくなります。

- 質問Aの較正を、質問Bに流用する（hashが違うため）
- モデルを替えたのに、定数を据え置く（modelが違うため）
- プロンプトを直したのに、定数を据え置く（hashが変わって較正が失効し、actが出なくなるため）

## 8. 契約テスト

試作では、**テストファイルを生成するのではなく、`shikii check <spec>...`という検査コマンド**にしました
(2026-10-16)。検査コマンドなら、言語に依存しません。CIで回せ、specを読む側と同じコードで検査できます。had-scorerの
`calibration_test.go`を一般化したものです。検査する内容は次のとおりです。

- 較正の`spec_hash`が、現在のハッシュと一致すること(文言を変えたのに定数を据え置いていたら、staleとして落とす)
- `method`が既知の値で、キーが揃っていること(手書きの較正ブロックを弾く)
- ラベル(storeと、`eval.labeled`のrawの行)で、較正後のactの閾値でのprecisionが`thresholds.act`以上であること
- 確率が答えを見分けていること(AUCの95%区間が0.5に届かない。選ぶ問いでは、一番上の答えの確率と、それが合っていたかで測る)

以下は、当初の案(テストを生成する案)です。中身は、上の検査と対応しています。

- specの`question` / `state.template` / `options`が逐語で一致すること（較正を当てた時の文言から動いていない）
- 較正の定数の境界: ラベルの集合の「負例の上限」が`ask`未満、「正例の下限」が`act`以上、境界の例が`act`未満であること
- 単調性: 確率が上がっても、帯が下がらないこと
- モデル名と定数の組（起動時にstderrに出すだけでなく、テストで縛る）
- `required`が欠けると、`abstain`になること（負例）
- taintedの時に、hostedに送らないこと（負例。実際にモックのendpointを立てて、呼ばれないことを確かめる）

テストは**生成して、リポジトリに置きます**。CIで落ちる形にします。

## 9. ドリフト監視と撤退

試作は`shikii drift <spec> --model M --window N`です(2026-10-16)。直近N件のラベルで、Brierが較正の時に記録した値より
+0.05以上悪化したか、actでのprecisionが`thresholds.act`未満なら、警告してexit 1で終わります。
`ask`由来のラベルでの一致率(利用者がモデルの最上位の答えを選んだ割合)も出します。

- (spec, model)ごとに、直近N件の`ask`帯での一致率と、`act`の取り消し率を出します。
- 較正の時のBrierから一定以上悪化したら、warningを出します。`act`を止めて`ask`に落とすかどうかは、specの設定で決めます。
- 一定期間の「当たり」（利用者が従った回数）が閾値を割った判定には、「外せ」と言います。claude-jevがpost-tool-useの判定を、当たり0件を理由に外したことを、自動で行うものです。
- 新しいモデルが出たら、同じラベルの集合で較正して、Brierを並べます。差し替えるかどうかを決める材料にします。

## 10. 検証計画（公開前に通すもの）

抽象が正しいかどうかは、**既にある2つの判定を、同じspecで表し直せるか**で決めます。特例が要るなら、抽象が間違っています。
既存のコードを呼ぶのではなく、同じ判定を新しいフレームワークの上で作り直します。

1. claude-jevの`prompt-intent`（5択のchoice）を、specに書き直します。
   - ホストのJevと、llama.cppのKev-4Bの両方で動かします。
   - taintedのセッションでhostedに行かないことを、負例で確かめます。
2. had-scorerの`similarity`（noul）を、同じspecの形で書きます。
   - `calibrate`が、今のbias/Tと同等の定数を出すことを確かめます。
   - 生成された契約テストが、今の`calibration_test.go`と同じ4つの境界を縛ることを確かめます。
   - わざと質問文を1語変えて、較正が失効し、actが出なくなることを確かめます（RED）。
3. 2本とも通ったら、記録 → ラベル → 較正し直し、の輪を閉じます。
   - `ask`で選んだ答えが、次の`calibrate`に反映されることを確かめます。
4. ここまで来たら、公開する価値があります。

進捗(2026-10-16): 1〜3まで通りました。
- prompt-intent: v2の文言で、Kev-4Bにvectorの較正を書き戻しました(62件、CVのprecisionは0.963)。
- same-issue / same-inquiry(各32組。不具合報告の重複と、問い合わせが同じものかの判定): Kev-4Bは両方ともplattでした(生のBrierは0.038 → CVで0.035、0.030 → 0.020)。
  OpenJevは両方ともidentityでした。2026-10-17に題材を差し替えて、測り直しました(それより前のはい/いいえの数字は別の題材のもので、公開物には残しません)。
- 輪: claude-jevのhookが`prompt-kind.yaml`で判定し、Stopの時に、作業ツリーの変化から`edit` / `!edit`を付けます。この流れが稼働しています。
  ラベルの出どころは、「利用者がaskで選んだ答え」ではなく、**結果**(変更したかどうか)になりました。部分ラベルの`!x`は、このために足しました。
- scoreの帯は、`thresholds.level: k`で`P(level ≥ k)`を見ます(同じ日に追加)。同一の不具合の組で、topの0.54がP(≥3)では0.95になりました(Ternary-Bonsai-27B、readout)。報告するprecisionも、同じ事象で測ります。
- 目的の確認(同じ日): 目的は**他人が使えるフレームワーク**で、same-issueやprompt-intentの精度は例にすぎません。
  それに合わせて、次のものを足しました。APIキーもGPUも無しで一周する`scripts/demo.sh`(偽モデル`cmd/fake-systemone`)、OpenRouterへの接続、英語のREADME、CIです。
- choiceの順序バイアスは、`shikii bias`で測ります(同じ日に追加)。Kev-4Bはflip 0/100、位置のずれ ≤ 0.024で、無視できます。
  Jevのjaggednessに載っている「選択肢の順序の偏り」は、学習済みの決定モデルでは出ないことがあります。そのため、測ってから補正を決めます。
- 普通のLLMの経路(2026-10-17): BonJevとBonsai 2 27Bは、`--local`をそこに向けただけで動きました。prompt-intent-v2でtop-1は0.968でした(Kev-4Bは0.919)。
  はい/いいえでは、PlattがCVで初めて選ばれました(差し替え後のsame-issueでは0.049 → 0.019)。「較正が要るモデル」(§7.1)の最初の実例です。詳しくは`integrations/bonjev.ja.md`にあります。
- 自前のアダプタ(2026-10-17): `cmd/shikii-readout`(`shikii-readout`)です。普通のGGUFを、System Oneの形式で使えるようにします。推論は自分では持たず、後ろにあるllama-serverの
  `/apply-template`と`/completion`で、選択肢の文字の確率を読みます。BonJevと同じ原理ですが、forkへのFFIも、内蔵の較正も持ちません。
  「フレームワークは推論を所有しない」(§3.2)は守ったまま、所有する範囲に「形式の変換」だけを足した形です。数字は`integrations/readout.ja.md`にあります。
- 記録の掃除(2026-10-17): `shikii gc`です。消すのは「古くてラベルの無い記録」だけです。ラベル付きの記録とラベルは、較正の材料として残します。
  既定では表示だけです(`--apply`を付けると書き換えます)。書き換えは、一時ファイルに書いてからrenameします。「捨てる」操作なので、変異を7つ入れてREDを確かめました。
- 正解の貯金と聞き直し(2026-10-17): 文言やモデルを変えても、人が付けた正解は本文と一緒に残ります。`calibrate`は、新しい(hash, model)で聞き直します(§6)。
  発端は、「少し変えるたびに人が判断し直すのでは」という指摘です。較正のキーの厳しさはそのままにして、変更のたびに過去の案件に戻って判断し直す費用を、人からモデルに移しました。
- `ask`帯で利用者が選んだ答えを拾う仕組み(2026-10-17): `shikii serve`の画面です。残りは等張回帰です。
- 聞き方の最適化(2026-10-17、`shikii tune`): 発端は、「答え(較正)にばかり力を入れているが、効くのは聞き方では」という指摘です。正解は文言に依らないので、
  候補の文言を、貯金した正解で人の手を借りずに採点できます(聞き直しと同じ仕組みです)。選ぶ基準は、top-1 → Brier → 同点なら今の文言のまま、の順です。選び方の当たり具合は、k分割のholdoutで出します。
  採用した文言は、別のファイルの新しいバージョンにします(元のファイルは残します)。較正も、採用と同時にします。§7.2の「順位の誤りは文言で直す」を自動にした形です。

## 11. 危ないところ

- **フレームワークは、ライブラリより失敗しやすい**。抽象が合わないと、誰も使いません。§10は飛ばしません。
- **大きく作らない**。specの形式と`decide`と`calibrate`の3つが動くまで、ほかのものは作りません。
- **市場は生まれて1か月です**。System One形式の上に、薄く乗ります。独自の呼び出し形式を作ると、llama.cppやOpenRouterの更新に置いていかれます。
- **ラベルの偏り**。`ask`帯からしかラベルが来ないと、確信の高い領域の較正を検証できません。そこで、`act`の取り消しと、時間が経ったことによる弱いラベルで補います。それでも偏るので、較正の結果に「ラベルの分布」を添えます。
- **弱いラベルの重み**。「取り消されなかった = 正解」は甘い見方なので、重みを下げます。重みは、較正の結果の信頼区間に反映します。
- **OpenJevは非商用です**。ローカルの既定は、Kev-4BかClef（Apache 2.0）です。

## 12. 確かめていないこと

2026-10-16の時点で確かめたこと:

- llama.cpp 0.6.0（brew、build 11429）の`/v1/systemone`は、**専用の決定モデル（Kev-4B）で動きました**。普通のチャット用GGUFで動くかは、まだ確かめていません。
- **日本語**: Kev-4B（英語のみと表記）は、v1の文言では、日本語の依頼文で`other`に確率が逃げやすくなりました（top-1は0.68。v2では0.913）。日本語のはい/いいえの組でも、
  正例3件がp≈0.6前後に沈みました。文言を具体的にすると大きく改善します（0.90）。ただし、日本語で本気で使うなら、OpenJev（日本語対応、非商用）か、評価のやり直しが要ります。
- **位置バイアス**: Kev-4Bでflip 0/100、位置のずれ ≤ 0.024でした。学習済みの決定モデルでは無視できます（`shikii bias`で測ってから決めます）。
- **弱いラベル + Platt**: 32ペア（境界の8件をw=0.5にした）で、素直に当たりました。ただし、逆転の判定からは、弱いラベルを外す必要がありました（§7）。
- **較正済みモデルへのPlatt**: 改善しません（CVでBrierが悪化）。identityとCVで比べる仕組みが要ります（§7.1）。

- **普通のチャット用GGUFでの`/v1/systemone`**: 本家のllama.cppでは通りません。Qwen3-8B Q4_K_Mでは`501 This model is not a decision model`になります。
  ロジットの読み出しをSystem One形式で出すBonJevを間に置けば、通ります(2026-10-17、Bonsai 2 27Bで確認。`shikii`の変更はなし)。
  自前の読み出しの経路は、本家のllama.cppしか無い環境のための保険になりました。
- **較正されていないモデル + Platt**: 効きます。Bonsai 2 27Bのsame-issue 32組で、生のBrierが0.049 → CVで0.019になりました。OpenJev(両方identity)との違いが、実機ではっきり出ました。
- **飽和した確率へのPlatt**: 素のNewton法は発散します(2026-10-17。`shikii-readout`のBonsai 2で、T=5e-7まで飛び、in-sampleのBrierが0.02 → 0.11になりました)。
  CVの比較がidentityに戻したので、事故は防げました。それでも、`calib.Fit`を、損失が下がる歩幅まで縮める直線探索付きに直しました(RED: その32件で再現、GREEN: Brier 0.018)。
  文字の読み出しでは確率が端に寄るので、普通のLLMではこの形が当たり前になります。
- **promptの配置は較正のキーの一部**: `shikii-readout`でstateを選択肢の前から後ろに移しただけで、Ternary-Bonsai-27Bのtop-1が
  0.919 → 0.968、日本語が0.870 → 1.000に動きました(2026-10-17)。同じ重みでも、配置で順位が変わります。そのためアダプタは、配置の名前を応答の`model`に
  付けて(`+state-last`)、較正のキーを配置ごとに分けます。順位の改善は較正では得られません(§7.2)。なので、普通のGGUFでは、配置と文言を先に測ります。
- **Julia-1（144M、多言語）**: 使えません。prompt-intent-v2でtop-1が0.129でした（5択の当て推量の0.2未満）。はい/いいえでは、逆転が22件ありました(当時の32組)。
  「日本語対応」という表記だけでは選べません。測って確かめ、このモデルは候補から外します。

まだ確かめていないこと:

- GitLuci/local-typed-decisionsなどの成熟度（スター・保守）
- 等張回帰がPlattに勝つn（手元の32〜66件では試していない）
- `!edit`の弱いラベルが数百件になった時、`drift`がどれだけ誤報を出すか（結果のラベルのうち、「変えなかっただけ」のものの割合）

## 13. 参照

### 一次情報・公式

- [Liquid AI: d1-ultra](https://www.liquid.ai/blog/d1-ultra)
- [ggml-org: New in llama.cpp: Decision Models](https://huggingface.co/blog/ggml-org/decision-models-in-llamacpp)
- [OpenRouter: openrouter-decisions skill](https://openrouter.ai/skills/openrouter-decisions)
- [OpenRouter: Jev Tutorial](https://openrouter.ai/docs/guides/community/jev-tutorial)

### 解説・まとめ

- [TypeSafe Jev project reference (gist)](https://gist.github.com/pjburnhill/adf8d28efcad9df037bfdece178ef965)
- [Firecrawl: What Is Jev?](https://www.firecrawl.dev/blog/what-is-jev)
- [benchlm: What Is Jev? and Its Limits](https://benchlm.ai/blog/posts/what-is-jev)
- [lalten.org: From Token Likelihoods to Choice Probabilities](https://lalten.org/drafts/llm_choice_models/)（温度と位置バイアスを較正した実例）

### 普通のGGUFで同じ仕組みを実装しているOSS

- [GitLuci/local-typed-decisions](https://github.com/GitLuci/local-typed-decisions)
- [allcodernet/llama.cpp-decide](https://github.com/allcodernet/llama.cpp-decide)
- [NotXf1le/choosekit](https://github.com/NotXf1le/choosekit)
- [ChezRD/bonjev](https://github.com/ChezRD/bonjev) — Bonsai(PrismMLのternaryなQwen)向けです。`/v1/systemone`を出すので、`shikii`からそのまま使えました(2026-10-17)。

### 踏まえた手元の実装（参考のみ。流用しない）

- had-scorer（別のプロジェクト、非公開）— noulの読み出し + Platt較正 + 2タスクの分離、契約テストの原型、読み出し方式の最初の設計
- `~/dotfiles/claude-jev/README.md` — 閾値の運用・taintの統制・撤退の判断の実例
