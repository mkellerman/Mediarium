# Original-file imports from a shared Plex library

**Decision** · A native Mediarium implementation is feasible for authorized media when the remote server grants the transfer. This preview implements discovery, ordering and read-only capability checks. It does not request file bytes. No extra container is needed for this design.

## What PlexArr does

The reviewed [server discovery and indexing code](https://github.com/rvanderend/plexarr/blob/53ba467b668b49c9703276fb79409015e60ff6c2/app/plex.py#L155-L198) maps single-part media versions to a server, metadata key, part key, size and quality. The [connection test](https://github.com/rvanderend/plexarr/blob/53ba467b668b49c9703276fb79409015e60ff6c2/app/main.py#L621-L631) reads the authenticated server's allowSync flag. The [transfer worker](https://github.com/rvanderend/plexarr/blob/53ba467b668b49c9703276fb79409015e60ff6c2/app/downloader.py#L156-L262) uses the server token and Plex's original part download request, resumes with HTTP ranges, restarts when the server ignores a range, treats permission denials as terminal and checks final length. It stages files for Sonarr or Radarr. This mechanism is independent of the Plex Web Save File menu.

## Proposed Mediarium integration

1. Keep availability-only mode as the default. Add an explicit import mode for servers whose owners permit local copies. Check the authenticated server's permission before offering an import. Unknown and denied flags are ineligible. A positive flag is a hint. Only the response to an authorized file request establishes that the item is downloadable.
2. Before the early returns in huntMovie and autoGrabTV, select a ranked candidate. Verify the exact edition or episode and quality profile. Reject ambiguous matches and multipart files initially. Check selected audio streams separately from library labels. Never treat a missing source as a successful local import.
3. Use the queue claims in grabMovieOpts and grabTVOpts to avoid duplicate work. Give Plex its own protocol and persist opaque identifiers only. In prepareDownload branch before the existing non-torrent Usenet routing. Re-resolve the owner's current share, server identity, permissions, library membership and part on each attempt. Keep tokens out of URLs, queue records, logs and the browser.
4. Use the verified direct HTTPS client with redirects disabled. Validate part paths, expected content length, disk budget and resume offsets. Stage under the queue work directory. Honour cancellation and rate limits. Atomically publish complete files to the existing movie or episode organizer and refresh the local server after successful import.
5. On denial stop that candidate. On failure try the next authorized match, then apply the configured fallback. Do not retry authorization failures, blocklist unrelated releases or send a Plex reference to an external downloader.

## Verification before enabling imports

Use a server-owner-approved test video. Check allowed, denied and revoked permission, wrong episode, offline primary, truncated body, ignored ranges, invalid partial responses, disk exhaustion, restart and simultaneous grabs. Verify the imported file appears once in local Plex. Real transfers and local Plex indexing remain untested.
