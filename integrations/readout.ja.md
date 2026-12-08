[English](readout.md) · **日本語**

# 普通のGGUFを、本家のllama.cppだけで決定モデルにする（`shikii-readout`）

学習済みの決定モデルが無くても、手元のGGUFを`shikii`の判定に使う方法です。forkもRustも、学習も要りません。

```
shikii ──/v1/systemone──▶ shikii-readout ──/apply-template, /completion──▶ llama-server(本家でも fork でも) + 任意の GGUF
                                 選択肢に A, B, … を振り、1 トークンだけ回して文字の確率を読む
```

## インストールと起動

```sh
# --alias が応答の model の元(アダプタが "+state-last" のような配置名を付ける) = 較正のキー
# -fa on(flash attention)、-ctk/-ctv q8_0(KV を 8bit)、-np 1(スロットを割らない)は速さのため。make server-gguf GGUF=… ALIAS=… でも同じ
llama-server -m <model>.gguf --port 8086 --host 127.0.0.1 -c 4096 -ngl 99 -fa on -ctk q8_0 -ctv q8_0 -np 1 --alias <name>
bin/shikii-readout --upstream http://127.0.0.1:8086 --port 8090                   # 起動時に /tokenize でラベルを検査
bin/shikii decide .shikii/decisions/prompt-intent-v2.yaml --local http://127.0.0.1:8090 -i message='README の誤字を直して'
scripts/eval-model.sh http://127.0.0.1:8090 <name>                                   # 他のモデルと同じ 5 セット
```

止める時は`pkill -x shikii-readout`を使います。llama-serverは、これとは別に止めます。

## 中身（`cmd/shikii-readout/main.go`、約600行）

依存するのは、標準ライブラリと、`internal/systemone`の並びを保つ機能だけです。

| 段 | 何をするか | 壊れていないかの検査 |
|---|---|---|
| 要求の解釈 | `questions`は、名前から質問への対応を表すobject。choiceのcriteriaは、**JSONの並びのまま**読む（Goのmapに入れない）。scoreはlevelの配列。noulは、criteriaが無いか、true/falseの説明を持つ | 選択肢が2〜26個でない時、型が分からない時、instructionsが無い時は422を返す |
| プロンプト | system+userの形。質問、`A. id: 説明`の列、**最後に**`<state>…</state>`、「Reply with one letter.」の順に並べる。stateを最後に置くので、同じspecの全問で先頭が共通になり、llama-serverの`cache_prompt`が効く。`--state-first`を付けると、古い配置になる。配置の名前は、応答の`model`に`+state-last`/`+state-first`として付く。並びが変わると確率が変わるので、較正のキーも変える | 提示の順・配置・接尾辞をテストで固定している |
| 配置の切り替え（`layout`） | 要求の`layout`で、要求ごとに配置を変える。この値は、specの`layout:`から来る。値は`state-last`（既定）/`state-first`/`plain`のどれか。plainでは、systemを使わず、質問、`- id: 説明`の列、`Input:`の後ろにstate、「Answer with the option id only.」の順に並べる。そして、文字ではなく**各idの最初のトークン**の確率を読む（最初のトークンは`/tokenize`の`with_pieces`で調べる）。2つのidの最初のトークンが同じなら、422を返す。既定以外の配置では、応答の`model`が`<土台>+<配置>`になる（較正のキーが分かれる）。知らない名前なら422を返す | plainの並び、idの読み方、modelの名前、422をテストで固定している（変異として、常に文字で読むように変えると落ちる） |
| chat template | upstreamの`/apply-template`へ、`chat_template_kwargs: {enable_thinking: false}`を付けて送る。4xxで受け付けられなかったら、これを外して送り直し、それ以後は付けない | 送り直すかどうかをテストしている |
| 接頭辞のwarm-up | Bonsaiの土台のQwen3.5/3.8系は、再帰層（Gated DeltaNet）を持つため、KVを途中まで巻き戻せない。接頭辞のちょうど末尾にチェックポイントが無いと、`cache_prompt`が効かず、毎回全部をprefillする（実測で`cache_n=0`、1問4秒）。そこで、specの接頭辞（`<state>`の手前まで）が変わった時だけ、接頭辞を`n_predict: 0`で先に流し、チェックポイントを作る。応答の`cache_n`が接頭辞に届かなければ、次の回にもう一度流す | 新しい接頭辞では1回流し、同じ接頭辞では0回、cache missの後にはもう一度流すことをテストしている |
| 読み出し | `/completion`を、`n_predict: 1`、温度1、切り捨て無し、`n_probs`の設定で回す。ラベルの文字の確率を拾い、正規化する。上位に入らなかった文字には、床（下限）として1e-6を与える | 床と、合計が1になることをテストしている |
| 応答 | llama.cppの決定モデルと同じ形（choice: probabilities/choice/confidence、score: "0".."n-1" + legend + 期待値、noul: P(yes)） | 型ごとにテストしている |
| 起動時 | `/v1/models`からmodelの名前を取り、`/tokenize`で26文字がどれも1トークンかを調べる | 2トークンになる文字があれば、起動しない |

このアダプタは較正を持ちません。返す確率は、文字のsoftmaxそのままです。較正は、`shikii calibrate`が(spec_hash, model)ごとに当てはめます。

9通りの変異（わざと壊したコード）を使って、テスト9本がそれぞれREDになることを確かめてから、GREENにしました（2026-10-17）。変異の中身は、criteriaをソートする、noulをP(no)にする、床を0にする、送り直しを止める、scoreの見出しを変える、配置を逆にする、modelの接尾辞を落とす、warm-upを送らない、cache missで再びwarm-upしない、です。

### 速さ（2026-10-17、同じ4問を続けて測定）

1問目の時間には、シェーダの構築とwarm-upが含まれます。

| 構成 | 1問目 | 2問目以降 |
|---|---|---|
| state-first、warm-up無し（最初のバージョン） | ≈5秒 | ≈4秒（毎回280トークンをprefill、`cache_n=0`） |
| state-last + warm-up、forkのllama-server（Bonsai 2 PQ2_0）、`-fa on -ctk/-ctv q8_0 -np 1` | 4.8秒 | **0.83秒** |
| state-last + warm-up、**本家** llama.cpp 0.7.0（Ternary-Bonsai-27B Q2_g64）、同じフラグ | 4.0秒 | **0.58秒** |

確率は、配置とwarm-upを変える前と後で同じ値でした（0.999 / 0.996 / 0.997 / 0.998）。速くなっただけで、答えは変わっていません。
本家のほうが速いのは、このMacでは、Prism forkのPQ2_0のMetalカーネルより、本家のQ2_0のほうがprefillが速いためです（フォーク66 tok/s、本家は約130 tok/s）。

## 実測（2026-10-17、同じspec・同じラベル）

比較表は`../docs/model-comparison.ja.md`にあります。

### Ternary-Bonsai-2-27B PQ2_0（PrismML forkのllama-server、Metal）

| セット | 生の値 | 較正後のCV | 選ばれた方法 | BonJev（同じモデル、別の実装） |
|---|---|---|---|---|
| prompt-intent-v2 / 62 | top-1 **0.968**、prec@act 0.983 / rec 0.983 | vector 0.967 / 0.967 | **identity** | 0.968、生1.000 / 0.900 → vector 0.982 / 0.949 |
| ja 23 | top-1 1.000、rec@act 0.957 | 1.000 / 0.955 | identity | 1.000 |
| en 39 | top-1 0.949 | 1.000 / 1.000 | identity | 0.949 |
| はい/いいえ32組 | 当時の題材は差し替えたので、数字は載せない。差し替えた後の数字は下の表にある | | | 同左 |
| 速さ | 1問≈5秒（156問で13分。prefix cacheが効くのはsystemまで） | | | ≈2.5秒 |

読み方:

- **順位はBonJevと同じ**です（prompt-intentの3セットとも、top-1が一致）。promptの工夫や内蔵の較正が無くても、文字の読み出しそのものは同じ結果にたどり着きます。
- **確率はBonJevより鋭く**なります（生のrecall@actは0.983 vs 0.900）。文字のsoftmaxは端に寄るので、生の値のままactの閾値0.75に届きます。
  その代わり、はい/いいえでは分離が極端すぎて、`calib.Fit`の素のNewton法が発散しました（T=5e-7、in-sampleのBrier 0.107）。
  CVはこれを捕まえて、identityに戻していました。ただし、発散は最適化の不具合だったので、同じ日に直線探索付きの方法に直しました（その32件は、今はテストになっています）。
- **較正が要るかどうかは、モデルではなく「モデル+読み出し方」で決まります。** 同じBonsai 2でも、BonJev経由ではPlattが勝ち、アダプタ経由ではidentityが選ばれます。
  キーを(spec_hash, model)にし、modelを実装ごとに違う名前にした設計が、ここで意味を持ちます。

### Ternary-Bonsai-27B Q2_g64（**本家** llama.cpp 0.7.0 build 11669、brew、Metal。fork無し）

| セット | 生の値 | 較正後のCV | 選ばれた方法 |
|---|---|---|---|
| prompt-intent-v2 / 62 | top-1 0.919、prec@act 0.966 / rec 0.982 | vector 0.934 / 1.000 | vector（recallが上がる） |
| ja 23 | top-1 0.870、prec@act 0.952 / rec 1.000 | 0.909 / 1.000 | identity |
| en 39 | top-1 0.949 | 1.000 / 0.947 | identity |
| はい/いいえ32組 | 当時の題材は差し替えたので、数字は載せない。差し替えた後の数字は下の表にある | | |
| 速さ | 1問≈5秒（156問で13.5分。state-firstの配置で、fa/KVは既定） | | |

読み方:

- この表は、**本家llama.cppだけで普通のGGUFが決定モデルになった**という経路の証明です。精度はKev-4Bと同じです（all 0.919）。
  ただし日本語は0.870で、Bonsai 2の1.000に劣ります（土台のQwen3.6とQwen3.8の差です）。
- Bonsai 2に本家が対応したバージョンが出れば、こちらに差し替えるだけで、日本語の結果も良くなる見込みです。

### 配置をstate-last + warm-upにした後（2026-10-17、同じセット、`-fa on -ctk/-ctv q8_0 -np 1`）

| セット | Bonsai 2 PQ2_0（fork） | Ternary-Bonsai-27B Q2_g64（**本家0.7.0**） |
|---|---|---|
| prompt-intent-v2 / 62 top-1 | 0.968（state-firstと同じ）、生prec@act **1.000 / rec 1.000** | **0.968**（state-firstでは0.919）、生1.000 / 0.983 |
| ja 23 | 1.000 | **1.000**（state-firstでは0.870） |
| en 39 | 0.949 | 0.949 |
| same-issue / same-inquiry 32組のBrier（生 → Platt CV） | 0.024 / 0.059 → **0.016 / 0.014** | 0.048 / 0.033 → **0.024 / 0.020**。どちらも正と負を完全に分けた |
| 選ばれた方法 | すべてidentity | すべてidentity |
| 156問の合計 | **1分53秒**（state-firstでは13分0秒） | **2分13秒**（state-firstでは13分35秒） |

読み方:

- **stateを最後に置くと、本家側の27BがKev-4B並み（0.919）からBonsai 2並み（0.968）に上がり、日本語は0.870から1.000になりました。**
  速さのために変えた配置が、精度も動かしました。普通のLLMでは、読み出す対象（state）が答えの直前にあるほうが効きます。
- 同じモデル・同じ重みでも、promptの配置でtop-1が5ポイント動きます。そのため、配置の名前を応答の`model`に付けて、較正のキーを分けています。
- 順位の改善は、較正では得られない種類のものです（設計 §7.2）。普通のGGUFを使うなら、較正より先に、配置と文言を測ってください。

## 注意

- ラベルは、裸の1文字（A〜Z）です。chat templateが改行で終わる前提なので、先頭のトークンが裸の文字になります。数字は多くのトークナイザで2トークンになるので、使いません。
- 選択肢の並びで確率が変わる可能性（位置バイアス）は、学習済みモデルより高くなります。`shikii bias`で測ってから、補正を決めてください。
- `n_probs`の上位にラベルが入らない時は、床の確率になり、そのことがログに出ます。選択肢が多いspecでは、`--n-probs`を上げてください。
- 普通のLLMなので、質問文と選択肢の説明の書き方で順位が動きます。順位の誤りは、較正では直りません（設計 §7.2）。
