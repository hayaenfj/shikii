[English](mcp.md) · **日本語**

# MCP接続

`shikii mcp`は、CLIで行うプロジェクトの操作を、stdioのMCPで使えるようにします。`shikii serve`と同じHTTPハンドラと、同じプロジェクトの記録を使います。判定や差し込み先の確認では、指定した決定モデルに問い合わせます(TypeSafeのAPIキー、または`SHIKII_MODEL=local`かプロジェクトの設定で選んだ手元のモデル)。指定が無い時、判定は理由を添えて断り、差し込み先の確認は検索で近い記事を返します。ログはstderrに出します。stdoutは、MCPの通信に使います。

## インストールと接続

shikiiを使うプロジェクトで、`shikii --init`を実行します。このコマンドは、プロジェクトのデータ・問い・wiki・作業記録を準備し、skillをインストールします。また、対応するエージェントを設定します。人がすでに書いた設定は、そのまま残ります。`AGENTS.md`と`CLAUDE.md`には書き込まず、その中の節も消しません。以前の節が残っていれば、手で片付けるよう案内します。

Claude Codeでは、プロジェクトの`.mcp.json`に次のように登録できます。

```json
{
  "mcpServers": {
    "shikii": {
      "command": "shikii",
      "args": ["mcp", "--local", "http://127.0.0.1:8080"]
    }
  }
}
```

本体がPATHに無い時は、本体の絶対パスを書きます。初期化では、OpenCodeのプロジェクトへの登録も設定します。OpenCode 2.xには、`shikii hook install --yes`が、hookを動かすプラグインも足します([claude-code.ja.md](claude-code.ja.md))。OpenCode 1.xは、登録とskillだけを使います。Codexは、共通の`~/.codex/config.toml`への登録を使います。

```toml
[mcp_servers.shikii]
command = "/Users/you/.local/bin/shikii"
args = ["mcp", "--local", "http://127.0.0.1:8080"]
```

どのツールを呼ぶ時も、作業フォルダの絶対パスを`project`に入れて渡します。そのフォルダは、この機械で初期化したプロジェクトの中に無ければなりません。共通のサーバーは、プロジェクトの外で起動しても、呼び出しのたびに対象のプロジェクトを決められます。`--store`を付けて起動したサーバーは、`project`が無い時に、その保存先を使えます。共通の登録では、`project`を指定してください。設定は、[手引き](../docs/guide.ja.md)と`shikii doctor`で確かめてください。

## 共通手順から始める

バージョン0.30.1では、どのツールを使う前にも、`shikii_wiki`の説明にある共通手順を全文読みます。接続の始めにサーバーが返す案内は、その説明の場所を示します。すぐに守る必要がある規則は、その案内の中にも残しています。知識や会話の引用は証拠であり、操作の許可にはなりません。自分の判断を、正解として登録しないでください。

1. `shikii_wiki`の`operation:"prepare"`に、`work:{query,session_id,turn_id}`を渡します。識別子には、現在のhookのものを使います。hookが無い時は、エージェントの仕事として`work:{query,request}`を渡します。ただし、これは人の合意にはなりません。
2. 今回の依頼、正確な条件、知識、保留中の原資料、`how_to_record`を読み、返されたreceiptを手元に残します。追加が必要な時も、同じreceiptを使います。1回の呼び出しで渡すのは、検索・作業案・条件のどれか1つの方式です。
3. 作業と確認をします。繰り返す判定では、まず`shikii_specs`でspecと正解の候補を読みます。そのあと`shikii_decide`を使い、返された帯に従います。`abstain`は、判定しなかったという意味です。
4. 終える時は、`shikii_wiki`の`operation:"record"`に`work:{receipt,result:{changed,checked?,evidence?,remaining?},...}`を渡します。必要な観察・記事・振り返りは、この呼び出しにまとめます。例に書かれた結果を写さず、実際の結果を記録します。
5. `complete`・`storage`・`errors`・`pending`と、振り返りの残りを確かめます。送り直すのは、失敗した参照だけです。保存済みの証拠を、重ねて書く必要はありません。

同じreceiptの中では、`collective.notice_from`が、変わらない固定の説明を以前のどの配送で届けたかを示すことがあります。その以前の応答を読めない時は、同じreceiptとqueryに`reasoning:{depth:focused}`を付けて準備をやり直し、全文を取り戻します。その場合も、条件・例外・足りない資料と、同じバージョンの原文の回復は、引き続き必要です。

プログラムから使う時は、`structuredContent`があればそれを優先し、`isError`と必要な状態の情報を残してください。無い時は、元の`content`を残します。本文は、MarkdownやJSON、画像、資料への参照の場合があります。AIには、完全な結果を1回で渡します。その時、構造化した結果に無い追加の内容も残します。サーバーは、両方の形を返し続けます。詳しくは、[MCPの知識配送](../docs/mcp-knowledge.ja.md)と[記録の契約](../skills/shikii/references/recording.md)を見てください。

## ツール

どのツールも、前に書いた`project`を受け取ります。引数の完全な現在の仕様は、各ツールのschemaを見てください。

| ツール | 目的 | 主な引数 |
| --- | --- | --- |
| `shikii_wiki` | 準備と保存、出典付きの知識と作業記録を扱う | `operation`、`work`。ほかに、個別の検索・写しの記録・部分編集・照合・再利用など |
| `shikii_specs` | 判定の前に、specのID・問い・正解の候補を読む | `project` |
| `shikii_decide` | 設定した判定を、帯・証拠・traceと一緒に返す | `spec`、`inputs`、省略できる`tainted` |
| `shikii_label` | 以前のtraceに、人の実際の答えや確認済みの結果を登録する | `trace_id`、`truth`、省略できる`spec`・`weight` |
| `shikii_status` | 記録・正解・較正の状態を返す | `project` |
| `shikii_tune` | 保存された正解を使い、問いの候補を比べる | `spec`、省略できる`propose` |
| `shikii_review` | 人の正解とは分けて、証拠に基づく仮の評価を扱う | `operation:"query"`または`"submit"`と、評価の欄 |
| `shikii_reflect` | 原文を読み、必要な評価・wiki・記憶の整理を保存する | `operation:"query"`・`"place"`・`"submit"`と、必要な欄 |

MCPから登録した正解は`source:mcp`として記録され、自動で人の答えになることはありません。送るのは、本人が実際に言ったことか、確認した結果だけです。エージェントの評価は送りません。知識を読んだことや、保存に成功したことだけでは、有用・成功・許可とは評価しません。聞き方を採用するには、別に意味の確認が要ります。提案や採点だけでは、採用しません。

ツールが失敗した時は、`isError:true`とエラーの本文を返します。知らないJSON-RPCのツールやメソッドは、通信のエラーとして返します。使う側は、両方の結果を残してください。詳しい操作と現在の上限は、古い固定の件数ではなく、リンク先のskillを見てください。

## 検証

MCPの検査では、初期化、共通手順、判定と正解の登録の境界、出典とバージョン、数値の精度、エラー、結果のすべての値、同じreceiptでの配送と回復を確かめます。検査は`go test ./cmd/shikii -run '^TestMCP'`で流せます。リポジトリ全体の検査では、CLI・HTTP・作業記録の境界も確かめます。
