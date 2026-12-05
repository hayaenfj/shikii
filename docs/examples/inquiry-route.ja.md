[English](inquiry-route.md) · **日本語**

# 別の人の例: 問い合わせメールの振り分け（2026-10-18）

これは、shikiiを初めて使う人（このrepoの中身を知らないエージェント）の記録です。その人は、[日本語のREADME](../readme/README_ja.md)だけを頼りに、自分で決めた問題で一周しました。
prompt-intentのような「AIへの依頼の分類」ではない分野で、文書どおりに動くかを見るための試験です。ソースコードは、一度も読まずに済みました。

## 問題

問い合わせメールを、4つの窓口（請求 / 故障 / 解約 / その他）に振り分けます。入力は日本語の22件（窓口ごとに5〜6件）で、個人情報は含みません。

- spec: [`inquiry-route/inquiry-route.yaml`](inquiry-route/inquiry-route.yaml)（`shikii new inquiry-route --type choice --question … --option billing=… ×4 --input body --pii true --send-to local`で作りました。聞き方の候補の`variants:`は、3つを手で足しました。較正のブロックは外してあります。線（自信がそれより上なら当たると言える境目）は、使う人が自分のモデルで引きます）
- 過去の表: [`inquiry-route/past.csv`](inquiry-route/past.csv)（`body,truth`の22行です。`shikii import past.csv --spec .shikii/decisions/inquiry-route.yaml --out truths.json`で、答え合わせの材料になります）

## 一周した結果（Kev-4B Q4_K_M、手元のllama-server）

| 段 | 結果 |
|---|---|
| `shikii init` → `shikii new` → `shikii decide`で1件 | 通った。`band=ask top=billing p=0.915 calibrated=false`（線が無いので、人に確かめる） |
| `shikii serve` + `POST /v1/decide`で22件 | top-1は、22件中20件が正解。帯は、21件がask、1件がdiscard |
| `POST /v1/label`で22件 | 間違った答え（`refund`）は、選択肢の一覧を添えて受け付けられなかった |
| `shikii calibrate --write` | 22件 < `eval.min_n` 50なので、書かなかった → specの`eval.min_n`を20に下げると書けた。選ばれた方法はidentity（生の確率をそのまま使える） |
| 較正した後の`decide` | `band=act`で、receiptが付いた。serveは、再起動しなくても新しい線を使った |
| `shikii tune`（候補3つ） | どの候補も今の聞き方に勝てず、`winner: current`になった（同点なら今のまま）。`.shikii/wiki/runs/`に、表と一行の学びが残った |
| 抜き取り（actの20件に1件）に答える | `/v1/queue`で`audit: true`の付いた判定に、`/v1/label`で答えられた |
| MCP（`shikii mcp`にstdioでinitialize / tools/list / tools/callを送る） | 道具は5つ。`shikii_decide`はJSONを返した。`init`が書いた4つの設定は、文書のとおりだった |

評価は5段階の3でした。その人の感想は次のとおりです。「READMEとhelpだけで、init → new → decide → labelまで迷わず進めた。50件未満でどう始めるか、serveのAPIの本文の形、specの書き方がどこにあるかは、READMEに無かった。そこは、エラーの文とskillを頼りに、推測で乗り越えた」。

## この試験で直したところ（同じ日）

- READMEの`curl`の例に`-H 'Content-Type: application/json'`が無く、そのまま打つと受け付けられなかった → 例を直した。また、`scripts/check-readme.sh`が、/v1へのcurlの例にheaderがあるかを確かめるようにした
- 正解が`eval.min_n`に足りない時、`calibrate`と`tune`の文が「何をすればよいか」を言わなかった（`tune`は、`--labeled`を渡しても同じ文で止まった） → 「正解を集めるか、試しならspecの`eval.min_n`を下げる」と言うようにした
- `shikii init`が`wiki/`を空で作るので、`tune`のrunページのリンク（型・モデルのページ）が切れていた。提案役が読む、出来合いの知識も無かった → `init`が、index.md・types/・patterns/・models/を写すようにした（すでにあるページは触らない）。runページは、実際にあるページだけをリンクにする
- `shikii bias`だけ`--store`が無く、`--labeled`が必須だった → calibrate / tuneと同じく、storeに貯めた正解の本文で動くようにした
- `drift`のask agreementが、当てはまる判定が0件でも`0.000`と出た → `n/a`と出すようにした
- `/v1/redo`に`spec`を付けないと、`unknown spec ""`と出た → 「specが要る。decisions/のファイル名」と言うようにした
- `status`の「human-checked so far」とreceiptの「human-checked act decisions」は、別の数なのに同じ言葉だった → statusは「audit answers so far」にした。receiptの数の意味は、[bands.md](../../skills/shikii/references/bands.md)にある
- 文書に足したこと: specの書き方がどこにあるか、serveのHTTP APIの一覧（[guide.ja.md](../guide.ja.md#serve-の-http-api)）、`.shikii/`の何をcommitするか、`shikii new`は対話でもフラグでも使えること、コマンドの出力は英語であること、`wiki/`に出来合いの知識が写されること

## 自分の問題で試すには

```sh
shikii init
cp <この repo>/docs/examples/inquiry-route/inquiry-route.yaml .shikii/decisions/   # または shikii new <id> で自分の問題を書く
shikii import <この repo>/docs/examples/inquiry-route/past.csv --spec .shikii/decisions/inquiry-route.yaml --out truths.json
shikii calibrate .shikii/decisions/inquiry-route.yaml --labeled truths.json --local http://127.0.0.1:8080 --write
shikii decide .shikii/decisions/inquiry-route.yaml --local http://127.0.0.1:8080 -i body='先月の請求額が二重に引き落とされているようです'
```

22件は、試しのための数です。業務で使うなら、`eval.min_n`を50以上に戻してください。そして、`shikii serve`の画面で答え合わせを続け、線を引き直してください。
