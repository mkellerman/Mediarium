# Preview a shared Audiobookshelf catalog

The preview runs in Mediarium and only reads metadata. Configure it independently
of the existing post-import server integration. A friend’s server should never
receive library refresh requests through this provider.

## Connect an account

Use a credential accepted as a Bearer token by the server for a limited user with
access to the desired books. Do not use the owner’s admin key. This version
does not accept passwords, refresh tokens or browser cookies. If the credential
expires, replace it in the secret file. If the server does not offer a suitable
credential, leave the preview unconfigured.

Create a private JSON file outside the repository, media folders and web root.
The example uses placeholders. Replace ownerId with the numeric **Mediarium**
user ID of the signed-in administrator. The alias must be unique for this owner.
Each entry must use a trusted HTTPS base URL, optionally including a reverse
proxy path, without the trailing /api. Do not paste credentials into the URL.

```json
[
  {
    "ownerId": 1,
    "id": "friend-a",
    "name": "Shared books",
    "url": "https://books.example.org",
    "token": "REPLACE_LOCALLY"
  }
]
```

Mount the file read-only. Ensure the service UID can read it and other users cannot.
For example, merge these keys into your existing Mediarium Compose service:

```yaml
environment:
  MEDIARIUM_ABS_ACCOUNTS_FILE: /run/secrets/mediarium-abs.json
volumes:
  - /srv/secrets/mediarium-abs.json:/run/secrets/mediarium-abs.json:ro
```

## Inspect metadata

Use the signed-in admin browser session. URL-encode IDs and use only aliases
and library IDs returned by the previous step.

1. Open `/api/audiobookshelf-preview` for your configured aliases. This step makes no network calls.
2. Open `/api/audiobookshelf-preview?server=friend-a` for accessible book libraries.
3. Open `/api/audiobookshelf-preview?server=friend-a&library=LIBRARY_ID` for audiobooks.
   Append `&offset=25` only if the response reports 25 as its next offset.
   Follow next even for empty pages. The server counts all books in batches of 25,
   including ebooks the preview omits. Missing and invalid items are also omitted.

The provider reads only GET /api/libraries and GET /api/libraries/{id}/items.
It lists title, edition IDs, author, narrator, series, year, language and abridgement
when available. It never requests files or changes progress. This preview has no
background sync, downloads, automatic fallback or permission to acquire anything.

A 409 means the account file isn't configured. A 500 indicates invalid or unreadable
configuration. A 404 means an alias or library is unavailable to this caller.
A 502 indicates an inconclusive upstream result, including expired credentials,
redirects, transport errors and incomplete pages. Never treat these as proof of absence.
