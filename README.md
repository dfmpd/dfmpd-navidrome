<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->

# dfmpd-navidrome

DFMPDの実験的な複合コネクタ。独立したGitリポジトリ・Go Moduleとして管理する。

```text
github.com/dfmpd/dfmpd-navidrome
```

一つの設定済みインスタンスからSourceとMetadataを提供し、Artwork／LyricsをMetadataの任意能力として同じプロセスへまとめる。音声は再生直前に私有Descriptorへ解決し、Coreの汎用配信経路へ渡す。
Navidromeへの変更・再生報告・スキャン・音声ファイルの保存ダウンロードは行わない。元ファイル検査用のprivate Descriptorは提供する。

## 依存とビルド

- Go 1.27.2以降。
- OpenSubsonic/Subsonic APIを利用できるNavidromeアカウント。
- Connector v2対応の `github.com/dfmpd/dfmpd-sdk`。

新SDKは未公開のため、開発中は `replace => ../SDK` を使う。
Coreのソースには依存しないが、現時点のビルドには隣接するSDKチェックアウトが必要。
SDK公開後に正式バージョンを指定してreplaceを除去する。単独cloneでの再現性はその後に検証する。

```sh
GOWORK=off go build -o ./bin/dfmpd-navidrome ./cmd/dfmpd-navidrome
GOWORK=off go build -o ./bin/navidrome-check ./cmd/navidrome-check
```

## プラグインの起動と設定

`./bin/dfmpd-navidrome` は引数を取らず、SDKのstdio RPCを受け付ける。
stdoutは通信専用。ログはstderrに限定し、生の設定・HTTPエラーを出力しない。
識別名は `dfmpd-navidrome`、通信版は2、Source／Metadataカテゴリ版は各1。旧Artwork/Lyricsカテゴリ宣言はホストで明示互換を持つ。

ホストが `plugin.initialize` のparamsで渡す設定例:

```json
{
  "protocol_version": 2,
  "settings": {
    "server": "https://navidrome.example.invalid",
    "username": "example-user",
    "password": "example-password"
  }
}
```

`server`はNavidromeのベースURL（サブパス可）。認証情報・query・fragmentをURLへ含めない。
ユーザー名／パスワード方式、または `api_key` 単独を選ぶ。混在は拒否する。
パスワードはAPIへ直接送らず、標準のsalt/token認証を使う。
APIキー認証は接続先サーバーが対応している場合に利用できる。
初期化時にpingして認証を確認し、失敗した場合は能力を提供しない。

システムのCAストアとホスト名検証を使い、独自のCA無効化オプションは設けない。
HTTPも指定できるが通常はHTTPSを使う。リダイレクトには追従しない。
HTTP要求は8秒以内、JSON応答は2 MiB以内。自動再試行はしない。
GET queryには認証トークン／APIキーが含まれるため、サーバーやプロキシのアクセスログでも取り扱いに注意する。

秘密値を起動引数、Git、公開状態、診断ログへ記録しない。
本番設定の構文解析はホスト／ConfigLangが担当する。プラグイン自身が.envやTOMLを読む方式ではない。
Daemonではkind="connector"として登録し、有効なインスタンスをconnectorsで選ぶ。Playbackとは別登録で、同じバイナリを複数サーバー／アカウントへ設定できる。

## 実装した操作

- `metadata.get`: track／albumの既知IDから曲名、アーティスト、アルバム、長さ、MusicBrainz IDを取得。
- `metadata.artwork_list`: 同じ対象のcoverArtを取得し、セッション内で不変な画像IDを返す。
- `metadata.artwork_read`: 画像IDの指定範囲を返す。32 KiB／要求、画像全体16 MiB以内。
- `source.search` / `source.browse`: 曲の検索／一覧。offset/limit、上限50、64 KiBに収まるページへ短縮。
- `source.resolve`: 既知曲IDを認証付きのoriginal/raw stream DescriptorとMetadataへ解決。公開キューへURLを保存しない。
- `metadata.lyrics_get`: songLyrics v1/v2を確認し、原文・読み・翻訳を不変な文書ID付きで分割取得。
- `plugin.shutdown`: HTTP要求をキャンセルし、接続・画像・歌詞キャッシュを解放して終了。

参照は `{instance_id,kind,id}`。別サービスIDへの変換や曲名照合は行わない。
artist／recording／release参照は現在unsupportedとして返す。
Metadataは観測結果。Source.resolveの基本情報を現在曲として表示し、別提供元との自動照合・上書きは行わない。

ArtworkはPNG/JPEGのみ。サイズ指定1024で取得し、ヘッダーの寸法を検証する。
各辺8192px・合計32メガピクセルを上限とする。完全な画像デコードは表示／採用側の責務。
インスタンスごとのメモリキャッシュは32 MiB・64画像までのFIFO。
画像の内容が変わると別IDになり、古いIDを別内容へ置換しない。
キャッシュから消えたIDはnot_foundになり、分割取得中もその可能性がある。

## 接続確認

診断コマンドは環境変数、または明示指定した0600の.envファイルを読む。
ファイル指定時は、そのファイルを一つの認証プロファイルとして使い、欠落キーを環境変数で補わない。

```text
NAVIDROME_URL=...
NAVIDROME_USERNAME=...
NAVIDROME_PASSWORD=...
```

APIキー方式は `NAVIDROME_URL` と `NAVIDROME_API_KEY` を使う。
ファイルはKEY=value形式、任意のexport接頭辞、単一引用符のリテラル、二重引用符のGo形式エスケープを扱う。
シェル展開・変数展開・コマンド実行はしない。行末コメントは値として扱う。
ファイル内の値やURL、曲名は診断結果へ出力しない。

```sh
# Navidrome/から実行。親の.envはGit管理外。
./bin/navidrome-check -env ../.env

# 本物のプラグインを子プロセスとして起動し、RPCと全画像チャンク・終了回収も確認。
./bin/navidrome-check -env ../.env -plugin ./bin/dfmpd-navidrome
```

既知の曲IDを `-track` で指定できる。未指定時はgetRandomSongs(size=1)でアクセス可能な一曲を選ぶ。
これは診断専用であり、Source能力の実装／宣言ではない。
画像がない曲ではartwork_items=0が正常。JSON結果は接続・取得の成否と画像サイズだけを返す。

## 検証

```sh
GOWORK=off go mod tidy
GOWORK=off go test ./...
GOWORK=off go test -race ./...
GOWORK=off go vet ./...
GOWORK=off go build ./...
git diff --check
```

標準テストはHTTP/TLS fixtureと独立したテスト子プロセスを使い、実サーバー・アカウントを要求しない。
認証エラー、画像なし・不正データ、サイズ上限、キャンセル、TLS拒否、リダイレクト拒否、
アカウント別キャッシュ、秘密情報を含まないエラー、RPC初期化と終了を検証する。
Core側のopt-in `TestLiveNavidromeConnector` でもホストとの互換性を検証できる。

公開リポジトリ: https://github.com/dfmpd/dfmpd-navidrome 。
ライセンスの適用範囲は末尾のLicense節を参照。

## Lyricsと実用セットアップ

歌詞はミリ秒のタイムラインと独立レイヤーを保持する。正のoffset_msは早める指定。
cueの両端を含むUTF-8バイト位置は、元のcueLine文字列を正規化せず保持する。
Agent参照、行／単語の時刻、翻訳と読みの異なる行数を扱う。
サーバーがv1の場合はenhanced=false相当へ縮退し、未提供の翻訳・読みを生成しない。
文書は2 MiB、分割は32 KiB、インスタンスごとのキャッシュは最大8文書。

FoundationのSETUP.mdとtools/configure.pyを使うと、私有設定・バイナリをまとめて用意できる。
公開CLIでは `dfmpc search home "曲名"`、`queue add home ITEM_ID`、`queue play ENTRY_ID`、
`metadata`、`artwork`、`lyrics`、`state`、`watch` を使う。
実サーバーE2Eは検索・実音源のmpvデコード・操作・Lyrics・MPRISまで通過している。
検証はnull出力。実音出力と別の実アカウント／別サーバーの組み合わせは未検証だが、
別資格情報による分離をfixture、二つの独立インスタンスを実サーバーで検証した。

## Library browsing

Optional `source.children` lists artists/albums/playlists and children of
artist/album/playlist. Results preserve server order and playlist duplicates with
bounded paging. Core expands an album/playlist into atomic identity-only Queue
entries; playback still resolves just before use. Remote playlist editing is not
implemented. Existing source.browse/search remain compatible.

Use a separate instance ID per account/server, even when sharing this binary.
Core's optional credential binding injects password/api_key privately during
initialization; public server/username settings stay in the instance config.
See Core/docs/credentials.md and Core/docs/development-setup.md. This plugin does
not query the host keyring itself. A credential change requires explicit reload;
a different account must never reuse the old instance's identity namespace.
Real-server validation currently uses multiple instances of one authorized test
account, not multiple independent servers/accounts. No credentials are committed.

## Metadata facets and original file inspection

New processes advertise Source + Metadata, with `metadata.artwork_list/read` and
`metadata.lyrics_get` operations replacing separate category declarations. Current
Core preserves legacy configured requirements and public media APIs explicitly.
The diagnostic navidrome-check understands both forms.

Optional source.inspect issues a private original-download descriptor, separate
from playback Resolve. The host grants a bounded one-use resource to an independent
FileMetadata inspector. Real Free Stuff EP verification obtained 12 chapters and
preserved basic Source metadata; mpv chapter extraction is not used. Enhanced lyric
main/pronunciation/translation and agents remain independent; malformed UTF-8 cue
ranges and timings are rejected before caching. No lyrics or secrets are logged.

## ファイル編集なしのアカウント登録

更新したCore/SDKと本実行ファイルを使用し、実装名 `library` が登録済みなら、
`dfmpc setup` で対話登録できる。一行指定は次のとおり。

```sh
dfmpc setup add library --id home --set server=https://music.example.invalid --set username=alice --default
```

パスワードは非表示プロンプトで受け取り、DaemonがOSキーリングへ保存する。
自動処理は `--secret-stdin password` と `--json`、APIキーは `--form api-key` と
`--secret-stdin api_key` を使う。新規IDで複数サーバー/ユーザーを追加可能。
`plugin.describe_setup` (version1) は認証せず静的フォームだけを返す。
接続確認は別の通常初期化で行い、TLS検証は維持する。
アカウント追加にDaemon再起動は不要。保存と反映の結果は別々に返す。
Coreの `docs/setup-flow.md` に更新手順、スナップショット保存、復旧制限を記載。

## License

DFMPD-authored software in this repository is licensed under the
GNU Affero General Public License, version 3 or (at your option) any later
version (`AGPL-3.0-or-later`). See [LICENSE](LICENSE) for the version 3 text.

Third-party software and materials retain their own licenses. Running an
external program does not relicense it under this repository's license.

New standalone documentation is intended to use
[CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) and must carry
an explicit license notice. This policy does not retroactively relicense
existing documentation; files without a separate notice retain this
repository's existing license. Source code and code examples remain under
`AGPL-3.0-or-later` unless explicitly stated otherwise.
