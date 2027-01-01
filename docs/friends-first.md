# Friends First

In Settings → Downloading, open the page with “Where to download from”. The Friends First card has two independent, server-wide switches. Both default to off. Enable them as the administrator whose [Plex connection](plex-preview.md) or [Audiobookshelf accounts](audiobookshelf-preview.md) should be used. A switch also applies to requests from other users. Use this only on a trusted household instance, since a refusal reveals that a title is shared.

Enabling a source starts an inventory scan. The card shows counts by type. Check the preview endpoints for individual server connectivity. Scans use read-only metadata calls. Owned Plex servers are excluded. Each type caches keys in memory for ten minutes. A new request after expiry starts a fresh scan. Switching off clears that source. Switch it back on to refresh immediately.

* A match skips a new download. Movies use TMDB ID, with title and year when the shared item lacks an ID. Episodes use series name, season and episode number. Audiobooks use ASIN or title and author, without distinguishing narrators. Remakes with the same series name may match. Translated titles may be missed.
* A pack that targets any shared episode is refused. Individual missing episodes remain eligible.
* A complete check without a match allows the normal acquisition rules to run. No matching library, a failed source or an unfinished scan holds new grabs for that type. A request waits up to eight seconds. A scan can run for three minutes. Failed scans can retry on demand after one minute. Retry a refused manual request yourself. Automatic searches can try again on their next run. There is no pending download created by a refusal.
* The check runs before enqueueing movies, TV and audiobooks, including retries that create a new queue entry. Some indexer searches and RSS reads can still occur. Existing queue entries, unclassified links, music, ebooks and the YouTube archiver are outside its scope.

## Test without downloads

Use a separate instance with no download credentials, no indexers and Watchlist auto-add off. Verify the accounts through the preview endpoints first. Switch on one source, wait for counts, reload and confirm persistence. Verify the other source remains off. Try the second source independently. Use the fixture tests in the ARM64 workflow for match, miss, outage and queue refusal checks. Never paste tokens into the UI, logs or issue reports.

## Availability badges

Open a movie, expand a season on a series page, or visit a book detail or work page. For each matching server, the badge shows its Plex name or configured Audiobookshelf name. On iPhone, tap the badge to try the native app. Plex can open the selected item. Audiobookshelf opens the app with its current account. Use the adjacent TV or More button for the exact browser link, AirPlay guidance or Copy title. Other browsers open the item in a new tab. Sign in separately. See the [playback design](friends-playback-design.md) for limitations and device tests.

Only the administrator who enabled a source sees its badges. The acquisition check still applies server-wide. If several copies match on one server the first match is linked. Episode links use the episode's own Plex metadata key. The page reads the shared inventory once per series. A pending scan is retried automatically. Refresh the page after changing settings or accounts. A missing badge alone is not proof of absence.
