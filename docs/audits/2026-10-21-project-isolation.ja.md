[English](2026-10-21-project-isolation.md) · **日本語**

# プロジェクト分離の監査（2026-10-21）

対象は`caee172..01d2634`です。独立した2人の監査役が、プロジェクト別の保存先、共通画面、CLI/MCP、採点・較正を確認しました。**指摘は5件です（medium 2件、low 3件）。2026-10-21の修正依頼で、5件とも修正済みです。** 重複していた指摘は、1件にまとめました。以下の原因・再現・コード位置は、監査対象の`01d2634`の時点のものです。修正後の確認は、「修正と再検証」に書きました。

| ID | 深刻度 | 主分類 | 問題 | 状態 |
|---|---|---|---|---|
| SHK-20261021-001 | medium | data-protection | 別プロジェクトの較正が同時に走ると、報告と出力先が混ざる | 修正済み |
| SHK-20261021-002 | medium | input-validation | サブディレクトリで実行すると、init・new・tuneの保存先が分かれる | 修正済み |
| SHK-20261021-003 | low | data-protection | 保存先の検査エラーを無視し、既定のCLIがリンク先へ保存する | 修正済み |
| SHK-20261021-004 | low | data-protection | JSONLの末端ファイルのリンクを通じて、別の記録を読み書きする | 修正済み |
| SHK-20261021-005 | low | input-validation | 末尾に / のないURLを転送すると、spec・traceの指定が消える | 修正済み |

## 前提と確認範囲

利用者1人がローカルで使う前提です。HTTPはループバックで待ち受け、UIとAPIには利用者の認証がありません。プロジェクトは、登録した実パスのハッシュで選びます。プロジェクトごとの別ユーザーの権限や、tenantの認証は備えていません。POSTでは、Origin・JSONの種類・本文のサイズを検査します。

未認証の共通HTTPから、個別のHTTPまでの流れを追いました。CLI/MCPが保存先を決める処理と、会話・教訓・仮採点・正解・較正を保存する処理も追いました。同名のプロジェクト、サブディレクトリ、URLの相対参照、リンク、初期化、同時実行、出力先の復元も確認しました。実データ・設定・実モデル・稼働中のサーバーは変更していません。再現には、合成データ・偽モデル・隔離ディレクトリ・Go overlayを使いました。

通常の221件のGoテスト、画面の8検査、本番ビルドは成功しています。以下は、通常の検査で捉えられていなかった境界の不具合です。再現テストは、「問題が起きた」ことを確かめられた時に成功します。そのため、再現テストの成功は、実装が正常だという意味ではありません。

## SHK-20261021-001：同時に走った較正の報告が、別プロジェクトに入る

- **条件**：共通画面から、異なるプロジェクトの自動較正やtuneが同時に走る時です。通常の操作だけで起き、ファイル操作の権限や特殊な設定は要りません。
- **影響**：Aの較正報告がBのHTTP応答に入り、Aの報告は欠けます。終わった後も、出力先は終了済みのバッファに変わったままになります。較正ファイル自体が別の仕事に書かれることは、この再現では確認していません。
- **根拠**：`cmd/shikii/project.go:262`は、仕事ごとに別のserverを持ちます。`cmd/shikii/serve.go:537`と`cmd/shikii/serve_tune.go:40`は、それぞれのserverが持つcalibMuの下で、プロセス共通のstdoutを差し替えます。
- **再現結果**：合成したA/Bを置いた実際のhubに、`/v1/label`を送りました。偽モデルを待たせて、較正を重ねました。その結果、Bの応答にAの較正先が混ざること、Aの報告が欠けること、stdoutが正しく元に戻らないことを確認しました。別の再現では、race detectorも競合を検出しました。
- **原因**：守るべき状態はプロセス共通なのに、排他はプロジェクトごとになっています。
- **推奨修正**：報告先を、明示的なio.Writerで渡します。暫定的に直すなら、stdoutを捕捉する全ての経路で、プロセス共通の排他を使います。
- **受け入れ条件**：A/Bの較正とtuneを重ねても、各応答に自分の報告だけが入ることです。出力先が元に戻り、race検査も通ることも条件です。
- **既存項目との差分**：「tuneはstdoutを捕捉するため、較正を待たせる」ことは既知でした。今回のhubでは、別のserverの排他が効きません。そのため、待たせるだけでなく、報告が混ざり合います。2人の監査役から出た同じ指摘は、この項目にまとめました。

## SHK-20261021-002：CLIの既定の保存先がそろっていない

- **条件**：Gitリポジトリのサブディレクトリから、オプションで保存先を指定せずに、init・new・tuneを実行する時です。
- **影響**：newで作ったspecが、既定の画面/MCPに現れません。正解があるのに、tuneは「0 truths」で失敗します。initは、サブディレクトリに二つ目の保存先とMCP設定を作ります。
- **根拠**：`cmd/shikii/new.go:29`、`cmd/shikii/init.go:28`・`:35`・`:45`、`cmd/shikii/tune.go:70`は、cwdの`.shikii`を使います。一方、bindStore、MCP、serveは、プロジェクトルートを使います。
- **再現結果**：合成したrepoのdocs/でnewを実行すると、docs/.shikii/decisionsに保存されました。initは、docs/.shikii/wikiとdocs/.mcp.jsonを作りました。プロジェクトルートに合成ラベルを2件保存し、docs/からtuneを実行すると、「0 truths < eval.min_n=2」で失敗しました。同じcwd・spec・偽モデルのまま正規のstoreを明示すると、2件を採点して成功しました。
- **原因**：プロジェクトルートを解決する処理に移した時、これらのコマンドが漏れていました。
- **推奨修正**：明示した保存先は、そのまま使います。既定の作成・初期化・採点・MCP設定は、同じプロジェクト解決の処理にそろえます。
- **受け入れ条件**：プロジェクトルートとサブディレクトリのどちらから作成・初期化・tuneを実行しても、同じspec・wiki・正解・MCP参照先を使うことです。二つ目の保存先を作らないことも条件です。
- **他項との差分**：リンクや検査エラーがなくても起きます。SHK-20261021-003とは、別に直す単位です。

## SHK-20261021-003：保存先を受け付けない判断が、既定値で取り消される

- **条件**：同じUIDのファイル操作で、Aの`.shikii`を、Bの保存先へのリンクにする時です。遠隔や別UIDへの権限拡大は確認していないため、lowと評価しました。
- **影響**：AのCLIの入力が、Bの記録に保存されます。
- **根拠**：`cmd/shikii/project.go:79`のdefaultProjectStoreは、currentProjectStoreの検査エラーを`.shikii`に置き換えます。`cmd/shikii/main.go:176`などの呼び出し側は、検査をやり直しません。
- **再現結果**：currentProjectStoreは、リンクを受け付けませんでした。しかし、同じcwdで実際のcmdDecideを--storeなしで実行すると、Aの合成入力がBの記録に保存されました。MCP/serveも同じ既定値の解決を使うことは、実行はせず、コードを読んで確認しました。
- **原因**：保存先を受け付けなかったエラーと、単に既定値を選んだ場合を、区別していません。
- **推奨修正**：保存先の解決では、エラーも一緒に返します。受け付けなかった保存先では、読み書きと起動を止めます。
- **受け入れ条件**：`.shikii`や主要なサブディレクトリをリンクに差し替えても、既定のCLI/MCP/serveが受け付けないことです。リンク先のファイルを増やさないことも条件です。
- **他項との差分**：主要フォルダの検査では、リンクを既に受け付けないようにできています。次の項目の原因は、その検査を通る通常のフォルダの中にある、最終ファイルです。

## SHK-20261021-004：JSONLの末端ファイルのリンクをたどってしまう

- **条件**：同じUIDの操作で、Aのrecords/intent.jsonlを、Bの記録へのリンクにできる時です。Aの主要フォルダ自体は、通常のフォルダです。遠隔や別UIDへの権限拡大は確認していないため、lowと評価しました。
- **影響**：Aの画面APIがBの入力を返し、Aからの記録の追記もBに届きます。
- **根拠**：`cmd/shikii/project.go:91`の検査は、主要フォルダだけを見ます。`internal/store/store.go:644`・`:653`のJSONLの読み書きは、最終ファイルのリンクをたどります。
- **再現結果**：Aの保存先とhubの登録は、検査を通りました。AのGET queueに、Bだけに保存した合成markerが現れました。通常のAppendRecordによるAの追記も、Bに届きました。
- **原因**：フォルダを検査するだけでは、その下のファイルがどこを指すかを保証できません。
- **推奨修正**：JSONLを読み書きする時も、通常のファイルであることを確かめ、リンクは受け付けません。生成する領域の中間フォルダも、同じ方針にそろえます。
- **受け入れ条件**：records・labels・feedback・reviewsの最終ファイルと中間フォルダをリンクに差し替えても、別の保存先を読み書きしないことです。
- **他項との差分**：SHK-20261021-003を直しても、この経路は残ります。長文用の原文ファイルにはO_NOFOLLOWがあり、今回のJSONLとは違います。

## SHK-20261021-005：末尾に / を補う時に、queryが消える

- **条件**：`/p/<id>?spec=done-as-asked&trace=<合成ID>`のように、末尾の / を省いたURLを開く時です。通常生成されるリンクには、末尾に / が付いています。
- **影響**：307の転送先が`/p/<id>/`だけになり、どの判定とどの記録を開くかの指定が失われます。記録そのものは消えません。
- **根拠**：`cmd/shikii/project.go`のnewProjectHubは、末尾に / がない場合、queryを含まないp.URLに転送します。
- **再現結果**：隔離したhubで307を受け取り、Locationに元のspec・traceが含まれないことを確認しました。
- **原因**：正規のパスを組み立てる時に、RawQueryを引き継いでいません。
- **推奨修正**：正規化したパスに、元のqueryを残したまま転送します。
- **受け入れ条件**：末尾に / があってもなくても、同じspec・traceが開くことです。未知のプロジェクトは、これまでどおり受け付けません。

## 修正と再検証（2026-10-21）

- **001**：較正・tune・採用と、hookの中から同じプロセスで動かす実行は、報告先のio.Writerを呼び出しごとに渡します。HTTPの処理はstdoutを差し替えないので、別のプロジェクトを並行して処理できます。同じ仕事でspecを保存する時の排他は、そのまま残します。`TestProjectCalibrationsKeepTheirReports`は、実際のhubでの同時の較正と応答を確かめます。`TestProjectTuningKeepsProcessOutput`は、終わる順序を制御したtuneの出力先を確かめます。
- **002**：init・new・tuneも、プロジェクトルートを使います。initが作るMCP設定とAGENTS.mdも、同じ場所に置きます。newに明示した出力先やstoreは、そのまま使います。`TestProjectCommandsShareRootFromSubdirectories`の3つの経路で確かめます。
- **003**：フラグを全て読んだ後で保存先を決め、検査エラーをそのまま返します。リンクになった保存先は、CLI/MCP/serveが起動・推論・保存をする前に、エラーとして受け付けません。`TestProjectDefaultCLIRejectsLinkedStore`で、リンク先が増えないことと、MCP/serveも受け付けないことを確かめます。
- **004**：Storeは、通常のフォルダをos.Rootで開いたまま持ちます。そして、中間フォルダが同じものかどうかと、最終ファイルの種類を検査します。JSONL・正解の一括追記・会話・仮採点とそのロック・長文の原文は、どれも同じ経路で開きます。GCでの置き換えも、持っている親フォルダから行います。`TestStoreRejectsLinkedJSONLPaths`は、5種類×（末端ファイル・中間フォルダ・store自体）のリンクを確かめます。その時に、リンク先のファイルが変更されないことも確かめます。
- **005**：末尾に / を補う時も、RawQueryを引き継ぎます。`TestProjectHubRedirectKeepsQuery`で、spec・traceが残ることを確かめます。
- **OPS-SEED-001**：書き終えた一時ファイルだけを、最終名（本来のファイル名）で置いて公開します。既にある通常のファイルは上書きしません。テストでは、使い捨ての子プロセスだけにファイルサイズの上限を設けて、実際の書き込みエラーを起こしました。`TestSeedFailureDoesNotPublishPartialSpec`で、その時に最終名のファイルが残らないことと、再試行で4つのspecを正しく読めることを確かめました。

修正前は、5件の回帰テストが実行時に失敗しました。storeの中で長文の原文を保存するファイルをリンクにした場合と、初期化の書き込みが失敗する場合も、テストがREDになることを確認しました。修正後は、全228件のGoテスト、対象のrace検査（実行結果58件）、画面の8検査、make test（gofmt・vet・README/skill検査を含む）が成功しました。修正をわざと壊したコード（変異）も、計7件流し、実行時にREDになることを確認しました。内訳は、報告先・initの配置・保存先エラー・ファイルリンク・query・初期化を戻す変異と、tuneの古いstdout捕捉を使う変異です。

修正後の回帰の確認は、次のコマンドで行います。下にある過去の再現用overlayは、問題が起きることを確かめるための、古いバージョン向けの資料です。

```sh
go test ./cmd/shikii ./internal/store \
  -run '^TestProject|^TestStoreRejectsLinkedJSONLPaths|^TestSeedFailure' -count=1
go test -race ./cmd/shikii ./internal/store \
  -run '^TestProject|^TestStoreRejectsLinkedJSONLPaths|^TestSeedFailure|^TestHook|^TestNotebook|^TestReview|^TestRecordText' -count=1
```

## 再現資料

この機械の隔離ディレクトリに、再現コード・overlay・ログを残しています。使っているのは合成markerだけで、実際の会話や秘密は含めていません。

```sh
go test -overlay /tmp/shikii-independent-project-audit/overlay.json ./cmd/shikii \
  -run '^TestAuditReproduce(ProjectDefaultSymlink|HubCalibrationOutputCrossesProjects|HubFollowsLeafRecordSymlink)$' \
  -count=1 -v

go test -overlay /tmp/shikii-audit-ui-dvr_ndb2/overlay.json ./cmd/shikii \
  -run '^TestAuditUI(SubdirCommands|SubdirTuneReadsDifferentStore|HubPath|HostRead)$' \
  -count=1 -v
```

- `/tmp/shikii-independent-project-audit/`：project_audit_test.go、reproduction.log、leaf-record-link.log。
- `/tmp/shikii-audit-ui-dvr_ndb2/`：audit_ui_runtime_test.go、reproductions.log、tune.log。
- race検出：後者のoverlayで`-race -run '^TestAuditUIProjectConcurrentCapture$'`を使うと、競合を検出します。この検査は競合を実証するためのものなので、失敗することが再現結果になります。

## 未解決の運用事項と未確認範囲

- **OPS-SEED-001（既存の動作、low / availability、修正済み）**：seedAgentSpecsが最終ファイルを作った直後に、合成のI/O中断を一度だけ入れると、空のspecができることを確認しました。この空のファイルは、再試行の後も既存ファイルとして残ります。これは、以前の「既存ファイルを残す」方式にもある回復性の課題です。今回の差分の5件には数えていません。修正の条件は、中身が空のまま最終名のファイルを公開しない原子的な作成（途中の状態が見えない作り方）と、正常な既存ファイルを残すことを、両立することです。証跡は`/tmp/shikii-independent-project-audit/interrupted-seed.log`です。
- **CHK-HOST-001（未確認の境界）**：合成した不正なHostでGETを送ると、hubの一覧と、個別のqueueにある合成markerに、HTTP 200で届くことを確認しました。実際のブラウザとDNSを組み合わせて届くかは、確認していません。DNS rebindingによる攻撃が成り立つとは、断定しません。既存のS3のPOST Origin対策とは、別の確認事項です。
- 依存パッケージやCIの権限設定の再監査、別UID間の認証・認可、実利用の負荷、各OSの耐障害性は、検証していません。確認できた受け入れ条件は、上の回帰テストに記録しました。

この監査は、脆弱性がないことを保証するものではありません。5件とOPS-SEED-001は修正しました。CHK-HOST-001は、未確認の境界として残ります。push・公開はしていません。
