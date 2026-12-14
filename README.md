# Download Your Data

Download Your Data is one web product with two access boundaries:

- Anyone can browse the provider catalog, export guides, and Credits.
- A shared mpr-ui/TAuth account is required for provider data import,
  analysis, export, replacement, and deletion.

Netflix, OpenAI, and future analysis apps use one TAuth tenant and one
application user identity. Authentication to Netflix, OpenAI, or another data
provider remains entirely on that provider's own site.

## Current routes

**Find your data** groups export guides and tools by the data you need. Search
by service or data type. Amazon order history, Prime Video viewing history,
Facebook posts and photos, and Facebook messages link to the relevant
selection in their full export guides.

| Surface | Route | Authentication | Protected API |
| --- | --- | --- | --- |
| Find your data | `#catalog` | No | No |
| Provider guide | `#guide/{provider}` | No | No |
| Resource library | `/resources/` | No | No |
| Tools | `/tools/` | No | No |
| Authenticator tool | `/tools/google-authenticator/` | No | No |
| Password Merger | `/tools/password-merger/` | No | No |
| Credits | `#credits` | No | No |
| Provider application | `#app/{provider}` | Shared TAuth session | Yes |
| Viewing history analysis | `#app/viewing-history` | Shared TAuth session | Yes |

The [Password Merger contract](docs/password-merger.md) defines local CSV import, conflict selection, and export.
This browser tool operates without an account and keeps credentials out of application servers.

The [shared viewing history contract](docs/streaming-history-contract.md) defines platform-specific imports and combined Netflix, Prime Video, Crunchyroll, and YouTube reports and CSV export.
Each service retains its source records, counting units, and date precision.
Recognized source fields map automatically. Unfamiliar CSV columns or JSON fields open the same review on all four import pages.
F023 implementation requires local acceptance before publication.

There is no `#provider/{provider}` compatibility route and no end-user
operator CLI. The executable accepts only `serve`.

The path-based resource library is the indexable companion to the interactive
provider guides. Every resource uses a trailing-slash canonical URL, links to
related provider workflows, and derives its canonical, Open Graph, JSON-LD,
sitemap, and robots URLs from `DOWNLOAD_YOUR_DATA_PUBLIC_ORIGIN`. The
committed production artifact binds those signals to `https://dyd.mprlab.com`.
See the [SEO resource library contract](docs/seo-resource-library.md) for the page
inventory, evidence model, indexing rules, and publication boundary.

## Supported platforms

| Platform | Surface Type | Primary Input / Scope | Capabilities & Status |
| --- | --- | --- | --- |
| **Netflix** | Import with instructions | Viewing activity CSV | **Import (`#app/viewing-history?import=netflix`)** — Viewing dates and episode titles feed the shared dashboard. |
| **Crunchyroll** | Import with format help | [Captured profile-history CSV](docs/crunchyroll-provider-plan.md) | **Import (`#app/viewing-history?import=crunchyroll`)** — The CSV format and picker sit on one page. The dashboard preserves source status and groups episodes by series. |
| **OpenAI** | Interactive Workspace & Guide | ChatGPT Data Export ZIP (`conversations.json`) | **Live Guide (`#guide/openai`) & Workspace in Progress (`#app/openai`)** — Step-by-step export guide live; user-owned archive ingest, indexing, and hybrid semantic search engine contract in active development. |
| **Facebook** | Visual Export Guide | Meta Accounts Center Information Archive | **Live Guide (`#guide/facebook`)** — Product-specific visual export walkthrough, Accounts Center navigation, file format/media options, and first-party help links. |
| **Instagram** | Visual Export Guide | Meta Accounts Center Information Archive | **Live Guide (`#guide/instagram`)** — Product-specific visual export walkthrough, Accounts Center download steps, data type selection, and first-party help links. |
| **WhatsApp** | Visual Export Guide | Chat Export & Account Information Archive | **Live Guide (`#guide/whatsapp`)** — Product-specific visual export walkthrough for account info reports and individual chat history exports (`.txt`/media). |
| **Threads** | Visual Export Guide | Meta Accounts Center Export Archive | **Live Guide (`#guide/threads`)** — Product-specific visual export walkthrough explaining Threads export scope via Instagram Accounts Center. |
| **LinkedIn** | Visual Export Guide | LinkedIn Data Privacy Archive | **Live Guide (`#guide/linkedin`)** — Visual export guide for requesting account data archives (messages, connections, profile, activity) from Data Privacy settings. |
| **TikTok** | Visual Export Guide | TikTok Request Data Archive | **Live Guide (`#guide/tiktok`)** — Visual export guide for requesting and downloading personal account archives (profile, activity, comments, history) in TXT/JSON. |
| **X (Twitter)** | Visual Export Guide | Download Your Archive (ZIP) | **Live Guide (`#guide/x`)** — Visual export guide for requesting X account archive, password verification, and downloading personal ZIP data. |
| **YouTube** | Import with instructions | Google Takeout ZIP containing `watch-history.json` or `search-history.json` | **Import (`#app/viewing-history?import=youtube`)** — The guide covers the History JSON setting. The dashboard includes watches in viewing counts and shows searches in History and CSV export. |
| **Google** | Visual Export Guide | Google Takeout Multi-Service Archive | **Live Guide (`#guide/google`)** — Visual export guide for configuring Google Takeout multi-service exports, export frequencies, file sizes, and destination options. |
| **Google Authenticator** | Browser Conversion Tool | Google Authenticator export QR screenshots | **Live Tool (`/tools/google-authenticator/`)** — Simulated walkthrough and local browser conversion from export QR screenshots to setup keys for Apple Passwords. |
| **Amazon** | Prime Video import and export guides | Order History Reports & Personal Data Archive | **Prime Video import (`#app/viewing-history?import=prime-video`)** — Request instructions and a ZIP picker feed the shared dashboard. The Amazon guide covers order and Kindle exports. |
| **Passwords** | Password merger and export/import manual | Passwords CSV (`name`, `url`, `username`, `password`, `note`) | The catalog opens `/tools/password-merger/`. Export/import instructions stay in `/resources/apple-passwords-export/`. |

## Authentication boundary

The browser loads the literal `mpr-ui@latest` bootstrap and uses app-owned
`/config-ui.yaml` as its only authentication input. The generated provider map
preserves configured origins, identifiers, and session endpoints. Application code reacts to
the documented `mpr-ui:auth:authenticated` and
`mpr-ui:auth:unauthenticated` events. It does not load `tauth.js`, call TAuth
endpoints, inspect cookies or tokens, or infer login state from an API
response.

The Go API validates the TAuth session with
`github.com/tyemirov/tauth/pkg/sessionvalidator`. Every protected request
receives one immutable user containing the exact tenant and user IDs. Every
provider path is resolved below:

```text
<private-data-root>/users/<opaque-tenant-user-digest>/<provider>
```

An opaque resource identifier never grants cross-user access. An authenticated
request for another user's resource receives the same not-found contract as an
unknown resource. `DELETE /api/workspace` with the exact confirmation
`delete-download-your-data-workspace` removes all application-owned provider
data for the current user.

## Runtime configuration

`make up` reads this checkout's private `configs/.env`. It prepares the shared
TAuth API, starts the application and its `ghttp:latest` gateway, and checks all
three services. The gateway serves `http://localhost:8080` and forwards `/auth`,
`/me`, and `/api/me` to TAuth. Other requests go to the application. Values in
`configs/.env` take precedence over inherited `DOWNLOAD_YOUR_DATA_*` values.

Set `DOWNLOAD_YOUR_DATA_LOCAL_TAUTH_ROOT` to the absolute path to the TAuth
checkout that owns `tauth-local_tauth_data`. The existing TAuth runtime file
is `.cache/tauth-local/runtime.env` in that checkout. The shared TAuth database
holds the active `download-your-data-local` tenant. `make up` reuses a healthy
API or starts the API from TAuth's `local/compose.yml` on port `8082` using the
existing runtime and database.

The local `configs/.env` must contain all required authentication and ownership
values:

```text
DOWNLOAD_YOUR_DATA_ADDRESS
DOWNLOAD_YOUR_DATA_LOCAL_APP_UPSTREAM
DOWNLOAD_YOUR_DATA_LOCAL_TAUTH_ROOT
DOWNLOAD_YOUR_DATA_DATA_DIR
DOWNLOAD_YOUR_DATA_PUBLIC_ORIGIN
DOWNLOAD_YOUR_DATA_API_ORIGIN
DOWNLOAD_YOUR_DATA_TAUTH_URL
DOWNLOAD_YOUR_DATA_TAUTH_TENANT_ID
DOWNLOAD_YOUR_DATA_TAUTH_JWT_SIGNING_KEY
DOWNLOAD_YOUR_DATA_TAUTH_SESSION_COOKIE_NAME
DOWNLOAD_YOUR_DATA_TAUTH_REFRESH_COOKIE_NAME
DOWNLOAD_YOUR_DATA_GOOGLE_CLIENT_ID
```

The TAuth URL is the browser-facing gateway URL. Use the tenant ID, signing key,
cookie names, and Google Web client ID configured for the active local tenant.
`make up` checks the signing key and both cookie names against that tenant
through the loopback gateway before it reports readiness.
Hosted origins require HTTPS. Loopback development accepts HTTP. Use an absolute
path for the private data root. The same file supports these optional integration
values.

```text
DOWNLOAD_YOUR_DATA_TMDB_READ_TOKEN
DOWNLOAD_YOUR_DATA_INFERENCE_BASE_URL
DOWNLOAD_YOUR_DATA_INFERENCE_BOUNDARY
DOWNLOAD_YOUR_DATA_LLM_PROXY_URL
DOWNLOAD_YOUR_DATA_LLM_PROXY_TENANT_KEY
DOWNLOAD_YOUR_DATA_LLM_PROXY_JEV_MODEL
DOWNLOAD_YOUR_DATA_LLM_PROXY_REQUEST_TIMEOUT_SECONDS
```

Set all four `DOWNLOAD_YOUR_DATA_LLM_PROXY_*` values to enable Jev suggestions
in the shared import review. Use the server-side key for the Download Your Data
LLM Proxy tenant with its TypeSafe connection. When a user confirms the source field
names and requests a suggestion, Jev receives target-field instructions, confirmed
source field names, and aggregate type counts.
The staged viewing rows stay in the workspace. The user confirms every dataset mapping before import.

The public, API, and TAuth URLs use the same local origin. The application
listen address and Docker-only application upstream must reach the same server.
Use these commands to start and stop the application.

```bash
make up
make down
```

`make up` stays attached to its terminal. `make down` stops this checkout's
application and removes its gateway. The shared TAuth API and its database remain
available to other applications.

## Source layout

The repository root contains only project-wide entrypoints and governance.
Application ownership is explicit:

```text
cmd/download-your-data/  executable bootstrap
cmd/render-pages/        deterministic production Pages renderer
configs/                 local stack inputs and validated non-secret production profile
internal/httpapi/        authenticated HTTP and provider adapters
internal/                provider domains, storage, inference, and retrieval
frontend/                browser app, public resources, content, manifests, and images
scripts/                 repository-owned development and validation commands
testdata/                fixtures shared by multiple packages
Dockerfile               final Pages and Linux API artifact targets
```

Generated executables and browser-run state are not source. Remove them with:

```bash
make clean
```

## API boundary

`GET /api/health` is public and contains no user data. `/config-ui.yaml`,
`/resources/`, `sitemap.xml`, `robots.txt`, and static assets are public. Every
other `/api/*` route requires a valid TAuth session.

The protected API permits only the exact configured frontend origin, uses
credentialed CORS, and requires the per-process CSRF token for mutations.
Frontend requests use `MPRUI.authenticatedFetch()` with `credentials: include`.
Shared session recovery handles an expired request. Mutation replay requires
authorization before domain work. The API enforces that order. Remaining
request failures use the existing application error contract.
The [I017 migration record](docs/mpr-ui-migration.md) describes validation and publication gates.

Netflix supports user-owned CSV import, analytics, records, progress,
replacement, automatic title analysis, export, provider deletion, and complete
workspace deletion. OpenAI snapshots and search are user-scoped; browser
archive import and indexing remain unavailable until their authenticated job
lifecycle is implemented.

## Validate

```bash
make ci
```

The full gate runs formatting, static analysis, checked JavaScript, Go
contracts, matcher evaluation, local lifecycle checks, asset validation,
Linux/AMD64 Pages and API artifact smoke checks, and real-browser
public/authenticated workflows.

GitHub Actions runs the unit suite with `make test` for every pull request
and every push to `master`.

## Release and deployment

The repository owns one permanent versionless selected manifest.
It declares the static Pages artifact, Linux API image, retained
user-data volume, shared TAuth routes, Caddy route, and public health check. Its exact
non-secret topology is recorded in [`configs/production.yml`](configs/production.yml) and
[`docs/production-deployment.md`](docs/production-deployment.md).

Run the full deployment with one command:

```bash
make deploy
```

The target calls the installed Gateway `deploy` command with this repository's Git root through `--app-root`.
Install `fwd` on `PATH`, or set `FWD_EXECUTABLE` to the installed executable.
The wrapper sets `CI=1` and closes standard input.

Gateway v9 selects one version, reuses verified publications, and completes missing artifact preparation and publication before activation.
It publishes the container image to GHCR and the Pages files to a GitHub reference for that version.
It then activates the selected repository resources and verifies their basic health.
The optional `make release` command prepares artifacts.
The optional `make publish` command prepares and publishes artifacts.

The selected manifest explicitly declares `.mprlab/deploy/.env` through `environment.source`.
This field is optional when the process supplies all declared inputs.
Process values take precedence over values in the selected file.
The private file is ignored and excluded from Docker contexts.

Use the installed Gateway commands `app-plan-release`, `app-plan-publish`, and `app-plan-deploy` for non-mutating verification.
Supply this repository through `--app-root`.
These plans can contact production for observations and access checks.
Only the user runs `make deploy`.
