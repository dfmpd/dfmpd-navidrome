# Navidrome progress

- [x] Independent Git/Module and authenticated, system-CA-verified connection.
- [x] Metadata/Artwork direct lookup with per-instance immutable image cache.
- [x] Source search/paging/browse and private original-stream resolution.
- [x] Lyrics v1/v2 negotiation, main/pronunciation/translation layers, UTF-8 cue offsets and chunked immutable documents.
- [x] Integrate configured instances, queue and public information APIs through generic Core boundaries.
- [x] Test separate credentials/caches with fixtures; verify two independent instances against the supplied real server.
- [x] Exercise actual search-to-playback and Metadata/Artwork/Lyrics through the daemon and mpv.
- [ ] Publish repository/SDK only when authorized; remove development SDK replace.
- [ ] Hierarchical artist/album navigation, playlist editing, automatic credential renewal and reconnect remain future work.
- [ ] Verify with additional real servers/accounts; current fixture covers separate users on the same server.

## Daily-use library

- [x] Artists/albums/playlists browsing and paginated children.
- [x] Playlist duplicates and album children fixtures.
- [x] Real-server album-to-Queue playback and multi-instance routing.
- [ ] Real distinct accounts/servers and live populated playlist acceptance.
- [x] Metadata facet declaration and explicit original-file inspection, preserving old host configuration compatibility.
- [x] Free Stuff EP: 12 chapters from independent FileMetadata, chapter seek/refresh, actual audio backend and null E2E.
