[English](docker.md) · **日本語**

# Docker・Podmanで業務のAPIと画面を動かす

コンテナで起動するのは、業務の判定APIと、答え合わせの画面です。ホストのClaude Code・Codexにhookをインストールする操作は、[通常のインストール](../docs/readme/README_ja.md#始め方)で行います。

## 用意するもの

| 構成 | 必要なもの |
|---|---|
| Docker | 動いているDocker EngineとDocker Compose、リポジトリのclone |
| Podman | 動いているPodmanエンジンと、外部のCompose provider、リポジトリのclone |
| イメージをビルドする時 | ネットワーク。Node.js 26とGo 1.27は、ビルド用のコンテナが用意する |
| 初めて決定モデルを動かす時 | モデルをダウンロードする通信と、保存する場所。既定のモデルはTernary-Bonsai-27B Q2_g64（約7.6GB）。これは普通のチャット用のモデルで、shikii-readoutが決定モデルの形で答える |

[Docker Composeの説明](https://docs.docker.com/compose/)。Podmanの`compose`は、docker-composeやpodman-composeなど、外部のproviderを呼びます。そのため、Podman本体とは別にproviderが必要です。[Podman公式の説明](https://docs.podman.io/en/latest/markdown/podman-compose.1.html)。

## 初めての準備と起動

リポジトリをcloneします。そしてshikiiのフォルダで、最初にイメージをビルドし、業務の問いを1つ用意します。

```sh
docker compose build shikii
docker compose run --rm --no-deps shikii new same-issue --from decisions/same-issue.yaml
docker compose up
# → http://127.0.0.1:8095
```

`.shikii/decisions/`に問いをすでに用意したプロジェクトでは、起動から始めます。`new`は、同じ名前の問いがすでにあれば上書きしません。また、サンプルをコピーする時に、サンプルに書かれていた古い線（較正で決めた、自信がそれより上なら当たると言える境目）は持ち込みません。

Linuxでbind mountの所有者を合わせる時は、各composeコマンドの前に`env UID="$(id -u)" GID="$(id -g)"`を付けます。Composeの構成の`user`が、その値を使います。シェルのreadonlyなUID変数には代入せず、子プロセスに値を渡します。

Podmanの場合は、providerを用意し、同じ`docker-compose.yml`を`podman compose`から使います。Composeとモデルを組み合わせた一式の起動は、このアップデートでは実測していません。providerや、ホスト側のvolumeの権限も含めて確かめてください。

## 保存先とモデル

- プロジェクトを`/work`にmountします。こうすると、`.shikii/`の問い・知識・記録・正解がホストに残ります。コンテナを作り直しても、同じ資料を使えます。
- Composeは、llama.cppの公式サーバー、shikii-readout、shikiiを起動します。llama.cppは`0.0.0.0:8086`で待ち受けます。readoutは、`http://llama:8086`の準備を待ってから、`8080`で答えます。shikiiは、`http://readout:8080`の準備ができるのを待ちます(`TYPESAFE_API_KEY`を渡した時は、待たずに起動します)。ホストの画面は`127.0.0.1:8095`に出ます。OpenJevのような学習済みの決定モデルに替えても、readoutはその答えをそのまま通します。そのため、接続先を変える必要はありません。Kev-4Bは使えません。
- shikiiは、Dockerの`/.dockerenv`やPodmanの`/run/.containerenv`などを見て、コンテナの中かどうかを判断します。モデルやruntimeを替える時は、その構成の待ち受け先と接続先を確かめてください。
- おすすめのTypeSafeのJevを使うなら、`TYPESAFE_API_KEY`を環境変数でshikiiのコンテナに渡します。APIキーがあれば、`pii: false`の判定はJevに送られます。llamaとreadoutは、`pii: true`の判定にだけ使われます。使う判定が外部への送信を許していることも、確かめてください。
- 普通のチャット用のGGUFを使う時は、llama.cppとの間に`shikii-readout`を置きます。[変換役の条件と実行例](readout.ja.md)を見てください。これは、どのチャットAPIにもそのままつながる変換役ではありません。

HTTPの判定は`POST /v1/decide`に、正解は`POST /v1/label`に送ります。JSONのContent-Typeが必要です。[APIの一覧](../docs/guide.ja.md#serve-の-http-api)。

## イメージの中身とライセンス

`Dockerfile`は、Node.jsで画面をビルドし、Goで2つの実行ファイルをビルドします。それらを、実行用のdistrolessのイメージに入れます。ホストで使うだけなら、GoもNode.jsも要りません。このイメージは、rootでは動きません。

shikii本体のライセンスは`Apache-2.0 OR MIT`です。OCIの`org.opencontainers.image.licenses`に同じ式を付けます。`LICENSE`・`LICENSE-APACHE`・`LICENSE-MIT`・`THIRD-PARTY-NOTICES`は、`/usr/share/licenses/shikii/`に入れます。依存するもの、ベースのイメージ、モデルには、それぞれ自身の条件が当てはまります。
