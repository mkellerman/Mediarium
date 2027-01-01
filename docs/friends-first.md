# Friends First

In Settings → Downloading, open the page with “Where to download from”. The Friends First card has two independent, server-wide switches. Both default to off. Enable them as the administrator whose [Plex connection](plex-preview.md) or [Audiobookshelf accounts](audiobookshelf-preview.md) should be used. A switch also applies to requests from other users. Use this only on a trusted household instance, since a refusal reveals that a title is shared.

Enabling a source starts an inventory scan. The card shows counts by type. Check the preview endpoints for individual server connectivity. Scans use read-only metadata calls. Owned Plex servers are excluded. Each type caches keys in memory for ten minutes. A new request after expiry starts a fresh scan. Switching off clears that source. Switch it back on to refresh immediately.

* A match skips a new download. Movies use TMDB ID, with title and year when the shared item lacks an ID. Episodes use series name, season and episode number. Audiobooks use ASIN or title and author, without distinguishing narrators. Remakes with the same series name may match. Translated titles may be missed.
* A pack that targets any shared episode is refused. Individual missing episodes remain eligible.
* A complete check without a match allows the normal acquisition rules to run. An unfinished scan, failed account discovery or an unavailable required server holds new grabs. A deliberately excluded Plex library does not block fallback. A request waits up to eight seconds. A scan can run for three minutes. Failed scans can retry on demand after one minute. Retry a refused manual request yourself. Automatic searches can try again on their next run. There is no pending download created by a refusal.
* The check runs before enqueueing movies, TV and audiobooks, including retries that create a new queue entry. Some indexer searches and RSS reads can still occur. Existing queue entries, unclassified links, music, ebooks and the YouTube archiver are outside its scope.

## Plex source controls

The administrator who enabled Plex can manage servers in Download Rules. Save and check Plex applies edits together. Check now refreshes the inventory without changing any rule. Use the ID suffix to distinguish registrations with similar names. Disabling a server prevents connections to it. Re-enable and save to retrieve its libraries.

* Each server has independent movie and episode results. Healthy libraries remain visible when another fails. The default holds unmatched requests on failure. Enable “Continue to other sources” on a specific server to ignore its failed checks, including incomplete library pages. This can result in a duplicate. Account discovery errors still hold requests.
* Library switches exclude sections before scanning. New sections default to included. If all sources for a type are deliberately excluded, normal acquisition can proceed.
* English first and French first rank the preferred language above unspecified and other languages. Only modes exclude unknown and other languages. Assign a language per section to override labels like Films EN and Films FR. These are library preferences, not stream inspection.
* Lower priority numbers rank earlier within each language group. Ties use name then server ID. Badges show the first matching item per server. The permission hint is independent of matching. See [native Plex imports](plex-transfer-feasibility.md) for transfer safeguards.

## Import an authorized video

1. As the administrator who enabled Plex, choose **Settings → Downloading → Download rules → Friends First**. Check the server name and ID suffix. With permission to keep local copies, enable **Allow manual imports of authorized Plex videos** on that server and save. All import options default to off.
2. Add a missing movie or series to your library. Leave it unmonitored during manual testing. When the scan is ready, choose **Import** beside the appropriate server on the movie or individual episode and confirm. **Open Plex** still streams directly. An absent Import button can mean the source has no positive download grant, imports are disabled, or the local item is not missing.
3. Follow the **Plex** job in Queue. Confirm the imported file plays from your own server. Manual imports require a single version, a single video file, an exact TMDB movie or parent series ID, and matching episode coordinates. Retries start from the title. Transfers restart from byte zero.
4. After a successful manual import, refresh Download rules. Enable automatic movies and episodes separately for each authorized source. Only the verified type unlocks. Turning off imports or disabling the server clears both automatic switches when saved.
5. Enable Mediarium automation and monitor only titles you want copied. The scheduled hunt tries eligible Plex matches before indexers, including when no indexer is configured. It respects the normal automatic queue budget, quality profile and release checks. An unmatched title follows ordinary source rules. A matching shared title remains protected by Friends First if a copy cannot be acquired. Failed or stopped Plex candidates are skipped while their history remains. Another eligible server may be tried on a later hunt.

## Test without downloads

Use a separate instance with no download credentials, no indexers and Watchlist auto-add off. Verify the accounts through the preview endpoints first. Switch on one source, wait for counts, reload and confirm persistence. Verify the other source remains off. Try the second source independently. Use the fixture tests in the ARM64 workflow for match, miss, outage and queue refusal checks. Never paste tokens into the UI, logs or issue reports.

## Availability badges

Open a movie, expand a season on a series page, or visit a book detail or work page. For each matching server, the badge shows its Plex name or configured Audiobookshelf name. On iPhone, tap the badge to try the native app. Plex can open the selected item. Audiobookshelf opens the app with its current account. Use the adjacent TV or More button for the exact browser link, AirPlay guidance or Copy title. Other browsers open the item in a new tab. Sign in separately. See the [playback design](friends-playback-design.md) for limitations and device tests.

Only the administrator who enabled a source sees its badges. The acquisition check still applies server-wide. If several copies match on one server the first match is linked. Episode links use the episode's own Plex metadata key. The page reads the shared inventory once per series. A pending scan is retried automatically. Refresh the page after changing settings or accounts. A missing badge alone is not proof of absence.
