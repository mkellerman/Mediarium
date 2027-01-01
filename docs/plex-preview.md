# Shared Plex preview

This fork adds an on-demand, admin-only JSON diagnostic to the existing server.
No background worker, new container, acquisition route or database migration is required.

Use a signed-in administrator browser session with an **existing** connected Plex Watchlist.
The preview only reads that user's connection. Connecting a Watchlist through the normal
settings is a separate operation which can enable automatic additions. For a live trial,
use an isolated instance without indexers or download credentials and disable Watchlist
auto-add. Do not put Plex credentials in URLs, tickets, screenshots or test fixtures.

1. Open `/api/plex-preview` on the instance. This lists shared servers reported by
   plex.tv without contacting them. The nullable allowSync field is a resource hint.
   Neither presence nor absence proves file download permission.
2. With an ID from step 1 open `/api/plex-preview?server=SERVER_ID` to list movie and TV
   sections on that server. Only direct, remote HTTPS plex.direct connections are tried.
   Relay, custom domains and LAN-only servers are outside this preview.
3. Open `/api/plex-preview?server=SERVER_ID&library=LIBRARY_ID`. URL-encode each ID.
   Expect up to 25 movies or individual episodes. If next is present, append
   `&offset=NEXT`. Episode IDs refer to episodes, not the parent show's TMDB ID.
   Versions show only container, codec and resolution if the server supplies them.
   No file paths, server URLs or tokens are returned.

A 409 means the current account has no linked Watchlist. A 404 means the selected
resource is not visible. A 502 is an inconclusive lookup. Never treat an error,
unreported identifier or partial page as proof that an item is missing.
No file requests, download permission probes, watch state updates, library refreshes
or Usenet requests occur here. Do not use preview data to authorize transfers.

## Development

Run `go test ./internal/catalog/... ./internal/api -run 'Test(Preview|MetadataOnly|NoCredentials|UnknownIsNotEmpty)'`.
The provider tests use a synthetic HTTP transport. The API tests also exercise
a fake audiobook library through the same read-only interface. An Audiobookshelf
adapter would authenticate separately, use opaque library IDs and map edition
identifiers into the shared IDs field. It is not implemented here.
