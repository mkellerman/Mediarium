# Friends First · Playback design

**Status** · iPhone handoff implemented for preview. Device verification pending. Direct tvOS control is a separate proposal.

## Goal

Choose a friend's copy of a movie, episode or audiobook and get to it with as few taps as the receiving app supports. Preserve the selected server, distinguish shared access from local ownership and keep a reliable route back to the item if the app cannot navigate there.

## Interaction contract

| Surface | Primary action | Adjacent action | Recovery |
| --- | --- | --- | --- |
| Movie details on iPhone | Alex · Open Plex | TV icon opens Watch on Apple TV with AirPlay | Open in browser targets this movie |
| Episode row on iPhone | Alex · Open Plex | Same TV icon | Browser opens the episode, never the season |
| Book details and work pages on iPhone | Sam · Open Audiobookshelf | More opens Audiobook options | Copy title, select Sam's library and search, or open the exact book in the browser |
| Desktop and other browsers | Open the exact item in a new tab | None | Sign in to that service if needed |

Names above are examples. Show the Plex server name or configured Audiobookshelf alias. Do not infer the name of a person. When multiple servers match, show a separate action group for each, sorted by name. Use one link per server. Keep this order stable across detail views and episode rows.

### Layout and styling

Use the same FriendLinks component on every surface. On a title page place it after identifying details and before management controls. In an episode table keep it inside the title cell. Preserve local file status, monitoring, downloads and existing WatchLinks. Shared availability does not mark the item downloaded.

* Use the existing title-links and link-pill styles, MediaServerMark artwork and external-link icon. Do not introduce a new colour palette, poster overlay or competing primary download button.
* Pair the server name and service with text. Use bidirectional isolation for server names. Wrap long labels and keep the secondary action beside the matching server. On iPhone use at least 44 CSS pixels for touch height and 44 by 44 for icon controls.
* Use the existing modal backdrop, share header, focus trap, close control and button styles. The header identifies the task and source. Keep instructions short and actions close together. Dismiss with Close, Escape or a backdrop tap. Keep the user on the same title.
* Use service and server names in accessible labels. Mark the options button as opening a dialog. Check tab order, focus restoration, VoiceOver, light and dark appearance, narrow widths and large text on device.

## State and privacy

| State | Presentation |
| --- | --- |
| Source off, different owner or no match | No badge |
| Inventory loading | One polite checking message per page |
| Incomplete scan | Show unavailable and retry. Never present this as an acquisition miss |
| Match | A server-specific action group. Series lookup uses one request for all episodes |
| App missing, opens Home or wrong account | Keep the browser action reachable. Never start a timed redirect |
| User leaves Mediarium | Make no claim that the title opened or playback started |

Only the admin who enabled that source receives names and links. The household acquisition rules remain unchanged. The authenticated availability response is private and uncached by browsers. Return an exact HTTPS URL and an optional app URL generated from validated identifiers. Never include tokens, credentials, media paths or stream URLs. App launch requires a user tap. Do not probe for installed apps or send playback requests during discovery.

## Platform specifics

**Plex on iPhone.** Use the server identifier and movie or episode rating key in a Plex library URL. This is a best-effort navigation action. A reported warm-start regression can bring Plex forward without selecting the title. Verify both cold and warm launch on the installed version, including shared content. Keep the exact Plex Web route independent of the app URL.

**Audiobookshelf on iPhone.** The official app registers the audiobookshelf scheme. The reviewed URL listener handles sign-in. No supported item route was found. Launch only, with no OAuth parameters. Offer an explicit copy action for the title. The HTTPS item URL preserves the server base path. Never silently copy a title or assume the app changed accounts.

**Apple TV today.** The TV button opens instructions. Open Plex, start the video on iPhone, then select Apple TV through AirPlay where supported. Screen Mirroring is a secondary option where permitted. This path uses the phone as the sender. No remote command is sent to tvOS.

## Direct Apple TV playback proposal

Only expose **Play on [device]** after the installed Plex receiver has demonstrated remote playback support. First verify the receiver with a shared movie and episode from the same account. Legacy Plex Companion documentation does not establish compatibility with current clients.

1. Pair or select an authorized household receiver. Scope it to the signed-in account. Do not accept arbitrary destination URLs. Keep any pairing material server-side.
2. Show the selected room, title and server before starting. Require an explicit tap. Confirm before interrupting another session.
3. Resolve the authorized match again on the server. Reject stale or revoked access. Send a single request to the selected receiver. Avoid automatic retries that could restart playback.
4. Show **Starting…** while waiting. Only show **Playing on [device]** after the receiver confirms the matching item. On timeout, display **Playback unconfirmed** and offer the iPhone and browser actions.
5. Leave the control hidden on incompatible clients. Do not add a bridge container or change network exposure without a separate deployment decision.

## Release checks

- Automated checks cover server-specific Plex routes, token-free app launch, Audiobookshelf base paths, malformed identifiers and account isolation.
- Test Safari with each app installed and missing, plus cold start and backgrounded app. Confirm exact web recovery and no double navigation.
- Test two servers sharing the same title, a season with gaps, a long Unicode name and an account that does not own the source.
- Test same-network AirPlay on the target Apple TV with a shared movie and episode. Verify playback, audio and resume progress. No media should enter Mediarium's download queue.
- Before approving direct tvOS control, test wrong account, busy receiver, sleeping receiver, duplicate tap, network loss and stale access.

## Compatibility references

- [Plex iPhone launch report](https://forums.plex.tv/t/ios-deep-links-are-ignored-when-the-plex-app-is-already-running-work-on-cold-start/947992)
- [Plex Companion compatibility and version caveat](https://support.plex.tv/articles/203082707-supported-plex-companion-apps/)
- [Apple AirPlay guide](https://support.apple.com/en-ca/guide/tv/atvbf2be9ef7/tvos)
- [Audiobookshelf iOS registration](https://github.com/advplyr/audiobookshelf-app/blob/master/ios/App/App/Info.plist) and [URL handling](https://github.com/advplyr/audiobookshelf-app/blob/master/components/connection/ServerConnectForm.vue)

## Separate local import action

For a missing movie or episode on an import-enabled server, place Import beside the existing handoff controls. Confirm the selected source and local-copy permission before queueing. Show Checking and Queued states, then use the existing queue for progress. Opening a streaming link, viewing a badge or browsing a book never requests a video transfer. Scheduled imports have independent, verified opt-ins in Download rules.
