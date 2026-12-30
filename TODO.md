# Navidrome progress

- [x] Independent Git/Module and authenticated, system-CA-verified connection.
- [x] Metadata/Artwork direct lookup with per-instance immutable image cache.
- [x] Source search/paging/browse and private original-stream resolution.
- [x] Lyrics v1/v2 negotiation, main/pronunciation/translation layers, UTF-8 cue offsets and chunked immutable documents.
- [x] Integrate configured instances, queue and public information APIs through generic Core boundaries.
- [x] Test separate credentials/caches with fixtures; verify two independent instances against the supplied real server.
- [x] Exercise actual search-to-playback and Metadata/Artwork/Lyrics through the daemon and mpv.
- [x] Publish repository/SDK only when authorized; remove development SDK replace. (SDK公開済み。利用側の依存固定・独立検証も完了。)
- [ ] Playlist editing, automatic credential renewal and reconnect remain future work; hierarchy is implemented below.
- [ ] Verify with additional real servers/accounts; current fixture covers separate users on the same server.

## Daily-use library

- [x] Artists/albums/playlists browsing and paginated children.
- [x] Playlist duplicates and album children fixtures.
- [x] Real-server album-to-Queue playback and multi-instance routing.
- [ ] Real distinct accounts/servers and live populated playlist acceptance.
- [x] Metadata facet declaration and explicit original-file inspection, preserving old host configuration compatibility.
- [x] Free Stuff EP: 12 chapters from independent FileMetadata, chapter seek/refresh, actual audio backend and null E2E.

## 公開SDK依存と文書再編（2026-12-30）

- [x] SDK `v0.0.0-20261230133754-df96cfdf902a` の公開を確認。利用側6モジュールからローカルreplaceを除去。
- [x] 隣接SDKなしの各利用側一時コピーでtest・race・vet・buildを確認。
- [x] 利用側の依存固定と人向け文書の再編を完了。
- 人向け文書はWebsiteで目的別に再編。厳密な型・通信契約と過去の検証記録は各リポジトリへ残す。
