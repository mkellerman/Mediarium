# Native Plex imports

**Preview status** · Manual imports and opt-in scheduled acquisition are implemented. The [setup guide](friends-first.md) explains how to enable them. Verification with a real server is per administrator, Plex server ID and media type. No live media is required for CI.

The reviewed [server discovery and indexing code](https://github.com/rvanderend/plexarr/blob/53ba467b668b49c9703276fb79409015e60ff6c2/app/plex.py#L155-L198) maps single-part media versions to a server, metadata key, part key, size and quality. The [connection test](https://github.com/rvanderend/plexarr/blob/53ba467b668b49c9703276fb79409015e60ff6c2/app/main.py#L621-L631) reads the authenticated server's allowSync flag. The [transfer worker](https://github.com/rvanderend/plexarr/blob/53ba467b668b49c9703276fb79409015e60ff6c2/app/downloader.py#L156-L262) uses the server token and Plex's original part download request, resumes with HTTP ranges, restarts when the server ignores a range, treats permission denials as terminal and checks final length. It stages files for Sonarr or Radarr. This mechanism is independent of the Plex Web Save File menu.

## Mediarium implementation

- The administrator selects a server and missing local target. The backend accepts identifiers only. It checks the account-scoped inventory, selected section, current share, authenticated permission, item identity and single original file. Shared servers must support direct, verified HTTPS. A refused or unknown grant blocks imports.
- The queue holds a sealed job descriptor with opaque identifiers and an expected file size. Plex credentials and addresses are resolved afresh before transfer. A dedicated protocol bypasses external Usenet clients. Staging, cancellation, progress, free-space checks and the existing movie and TV organizers handle the job. No file path from a remote server is used on disk.
- The worker rejects redirects, unexpected response status, invalid headers and incorrect lengths. A private temporary file is renamed only after completion. It cannot verify a source checksum. Pause and retry restart the transfer. Multi-version items, split files, external subtitle copying and quality upgrades are outside this preview.
- Only a successful manual import with a matching tracked destination and original length unlocks the corresponding automatic switch. Enabling it is a separate action. Scheduled acquisition considers monitored missing titles, attempts up to 20 candidate checks per hunt, ranks by library preference and priority, and uses reported resolution for quality screening. Library language labels do not verify individual audio streams.
- A positive availability match still prevents external acquisition even if the file is ineligible. To retry a failed or stopped copy use Import from the title. Disable the affected server or library in Friends First if it should no longer count as available.

## Acceptance testing

Use an owner-approved, single-file movie and an episode. Confirm each job completes once, appears in local Plex after a library refresh, and plays with the remote server disconnected. Verify automatic switches remain locked on other servers. Then monitor one other test title, enable only the corresponding verified switch, and inspect the next scheduled hunt. Disable automatic imports when finished.
