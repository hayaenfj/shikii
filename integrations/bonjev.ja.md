[English](bonjev.md) · **日本語**

# 接続例: 普通のLLMをロジット読み出しで使う（BonJev + Bonsai 2 27B）

学習済みの決定モデル（Kev / OpenJev）ではなく、普通のチャット用のLLMを決定モデルとして使う例です。
本家のllama.cpp 0.6.0の`/v1/systemone`は、普通のGGUFを`501 This model is not a decision model`で受け付けません。
そこで、選択肢の文字のlogitを1回のforwardで読んでsoftmaxにし、System Oneの形式で返すプログラムを、間に置きます。
それが[BonJev](https://github.com/ChezRD/bonjev)（Rust、MIT）です。
`shikii`の側は何も変えません。`--local`を、間に置いたこのプログラムに向けるだけです。

## インストール（macOS Apple Silicon、2026-10-17に確認）

```sh
git clone --depth 1 https://github.com/ChezRD/bonjev ~/git/third-party/bonjev
cd ~/git/third-party/bonjev
sh scripts/fetch-prism.sh cpu      # PrismML の llama.cpp fork のビルド済みライブラリ(macOS バージョンには Metal も入っている)
cargo build --release               # 約 40 秒
hf download prism-ml/Ternary-Bonsai-2-27B-gguf Ternary-Bonsai-2-27B-PQ2_0.gguf   # 7.2GB、Apache 2.0
./target/release/bonjev serve --model bonsai2 --no-vision --ctx 4096 --threads 8 --port 8083
```

```sh
bin/shikii decide .shikii/decisions/prompt-kind.yaml --local http://127.0.0.1:8083 --tainted -i request='fix the typo in README'
#  model=ternary-bonsai-2-27b  top=edit p=0.950  band=ask   ← 較正が無いので act は出ない(設計どおり)
scripts/eval-model.sh http://127.0.0.1:8083 bonsai2       # Kev-4B / OpenJev と同じ 5 セット
```

止める時は`pkill -x bonjev`を使います。モデルは、`~/.cache/huggingface/hub/models--prism-ml--Ternary-Bonsai-2-27B-gguf/`に残ります。

## 形の対応

| System One | BonJev | 備考 |
|---|---|---|
| `questions`は、名前をキーにしたobject | 同じ | 配列ではない |
| choiceの`criteria`は、idから説明への対応 | 同じ。選択肢をW, X, Y, Z, A, …の1文字ずつに割り当て、そのlogitを読む | requestの並びの順を保つ |
| scoreの`criteria`は、levelの配列 | 同じ | |
| noulは、`criteria`が無くてもよい | 無ければ、true / falseの既定を使う | `true` / `false`以外のキーは422になる |
| 応答の`model` | 起動時に読み込んだモデルのid（`ternary-bonsai-2-27b`） | 較正のキーになる。requestの`model`は無視される |
| `probabilities` | 文字のlogitのsoftmax（+ BonJevに内蔵のtemperature / bias） | **較正されていない**。ここで`calibrate`を使う |

## 実測（2026-10-17、Ternary-Bonsai-2-27B PQ2_0、Metal、1問≈2.5秒）

| セット | 生の値 | 較正後（5-fold CV） | 選ばれた方法 |
|---|---|---|---|
| prompt-intent-v2 / 62 | top-1 0.968、precision@act 1.000 / recall 0.900 | precision 0.982 / recall 0.949 | vector |
| prompt-intent-v2 / ja 23 | top-1 1.000、recall@act 0.826 | 0.950 / 0.905 | vector |
| prompt-intent-v2 / en 39 | top-1 0.949 | 1.000 / 0.923 | identity（生の値で足りる） |
| same-issue / same-inquiry（noul、それぞれ32組） | 生のBrier 0.049 / 0.084、正と負は分かれた | Platt CV **0.019 / 0.028** | **platt** |

差し替えた後の題材では、Kev-4BでもPlattがわずかに勝ちます(0.038→0.035)。一方、Bonsai 2では0.049→0.019と、桁違いに良くなります。較正が要るかどうかは、モデルの触れ込みではなく、数字で決まります。
これは「較正が要るモデル」（設計 §7.1）の最初の実例です。また、フレームワークの較正が初めて役に立った測定でもあります。

## 注意

- 必要なのは、Prismのforkです。本家llama.cppの`ggml-*`とは混ぜないでください（forkのREADMEにある警告です）。
- 1-bitのQ1_0には、BonJevが対応していません。対応しているのは、ternaryのPQ2_0だけです。
- 確率はBonJevの内蔵の較正を通っています。ただし、それはモデル全体の温度であり、**specごとの較正ではありません**。そのため、(spec_hash, model)のキーで`calibrate`を当て直す前提は変わりません。
