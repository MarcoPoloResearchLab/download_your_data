# Shared Viewing History Contract

The private dashboard combines Netflix, Prime Video, Crunchyroll, and YouTube viewing history.
Open `#app/viewing-history` after shared authentication.
The catalog's **Data analysis** link opens this dashboard. Its **Import** actions open platform-specific pages.
Each import page pairs the platform's export instructions with a format-specific upload button that becomes available after sign-in. **View dashboard** opens the shared overview and History.
The workspace provides Overview and History views.
History shows one expandable row per title, ordered by the most recent matching entry.
Open a series to see episode names and their viewing entries. Open a movie to see its viewing entries and source details.
File management and source details use expandable controls.
Select all services or one service with the same date and title filters.

## Inputs

| Import page | File |
| --- | --- |
| `#app/viewing-history?import=netflix` | Netflix viewing activity CSV |
| `#app/viewing-history?import=prime-video` | Prime Video personal data ZIP archive |
| `#app/viewing-history?import=crunchyroll` | Captured Crunchyroll profile history CSV |
| `#app/viewing-history?import=youtube` | Google Takeout ZIP with YouTube watch or search history in JSON |

The Netflix CSV accepts an optional UTF-8 byte-order mark and additional columns. The [Netflix input contract](netflix-provider-plan.md#first-canonical-scope) defines title selection and the handling of unavailable titles. Retained activities keep their supplied calendar dates and original CSV record numbers.

Crunchyroll accepts the captured profile history CSV defined in the [Crunchyroll source contract](crunchyroll-provider-plan.md).
The file uses UTF-8 with an optional byte-order mark. The importer recognizes `history_date`, `series_or_collection`, `title`, `crunchyroll_status`, `format`, and `crunchyroll_url` by name. Column order and extra fields can vary.
The importer accepts up to 32 MiB, 250,000 rows, and 16 KiB per field. The title and collection fields have an 8 KiB limit.
The source supplies calendar dates, collection and item titles, status text, item formats, and watch links.
The importer keeps each supplied row, including repeated rows for the same item.
Acquisition through Sony's privacy request remains a separate workflow.

For [Google Takeout](https://support.google.com/accounts/answer/3024190), select only the **History** dataset under **YouTube and YouTube Music**, choose **JSON** under **Multiple formats**, and select ZIP download.
The importer reads `watch-history.json` and `search-history.json` from safe archive member paths and checks the [Google activity fields](https://developers.google.com/data-portability/schema-reference/my_activity) for evidence that the records belong to YouTube or YouTube Music.
An archive can contain either or both history files and must contain at least one entry.
Limits are 64 MiB compressed, 128 MiB expanded, 512 ZIP members, and 250,000 history entries.
Watch entries use their supplied timestamps and group by validated video ID when available. A watch with no validated video ID retains its own identity.
Searches have separate title identities and remain visible in History and CSV export.

Prime accepts one ZIP archive with the supported member paths listed below. [headers.json](../internal/providers/primevideo/headers.json) describes the standard export headers. The importer matches source fields by name and validates the CSVs while reading the archive.
Archive text is input data.
`FileDescriptions.csv` is source documentation and does not control application behavior.

| Dataset | Source file | Role |
| --- | --- | --- |
| `viewing` | `Your Prime Video Viewing Activity/Viewing History.csv` | Primary playback timeline |
| `playback_details` | The same viewing file | Optional device and language fields |
| `watch_events` | `Your Prime Video Viewing Activity/Watch Events.csv` | Supplementary title records |
| `searches` | `Your Prime Video Viewing Activity/Search History.csv` | Search records |
| `purchases` | `Your Prime Video Library & Purchases/Purchases and Rentals.csv` | Rental and purchase records |
| `trailers` | `Your Prime Video Viewing Activity/Promotional Trailers Viewed.csv` | Promotional trailer records |

The importer supplies dataset counts, UTC date coverage, and unsupported filenames.
The browser automatically selects available viewing and playback-detail datasets.
The browser confirms this selection without a dataset form.
Playback details require the viewing dataset.
The active generation retains only selected records and their source references.

Limits are 64 MiB compressed, 256 MiB expanded, 128 archive entries, and 250,000 recognized records.
Each field has a 16 KiB limit.
Expanded entries above 1 MiB have a maximum compression ratio of 100.
The importer rejects unsafe paths, duplicate entries, and invalid source values.

## Field mapping

An unfamiliar or ambiguous layout opens a review beside the provider's download instructions. The review lists every dataset that needs a mapping, identifies its required fields, and preselects unambiguous name matches. Confirm the mappings together to continue import. Prime Video also opens review when a viewing CSV has unfamiliar columns and its playback duration, material type, or deletion field has no name match. Playback details use the viewing CSV's mapping.

Check that the listed values are field names before selecting **Suggest with Jev** for a dataset. For a CSV, verify that the first record is its header. LLM Proxy sends target-field instructions, confirmed field names, and counts from up to 128 sampled records. Row values, archive filenames, and workspace identifiers stay in the private workspace. You can assign fields manually without sending names to Jev.

The pending review remains available after restart. Confirmation binds the selections to the staged source, validates all records, and applies the provider's normal activation rules. The current report remains available during review. A review listing reads the last committed state while the writer processes a change. The next import mutation settles any completed review left by an interrupted write. Cancel removes the staged upload.

| Method and path | Contract |
| --- | --- |
| `GET /api/import-reviews` | Lists pending reviews and suggestion availability. Use `provider` to restrict the list to one source. |
| `POST /api/import-reviews/{provider}/{id}/mapping-suggestions` | Requests a suggestion for `dataset_id` with `field_names_confirmed` set to `true`. Returns `mapping` with field IDs assigned to column numbers or `null`. Missing or false confirmation returns `422` with `field_names_confirmation_required`. |
| `PUT /api/import-reviews/{provider}/{id}/column-mapping` | Accepts `datasets`, keyed by dataset ID. Each dataset maps fields to column numbers or `null`. Returns `202` with `accepted`. |
| `DELETE /api/import-reviews/{provider}/{id}` | Cancels the pending review. Returns `204`. |

A new source defines target field IDs, meanings, recognized names, and required fields through `columnmapping.Schema`. Its adapter supplies a bounded profile when recognition needs review and applies confirmed selections through its full record validator. The shared review API, Jev adapter, and browser form consume that schema.

## Measures

| Measure | Counting rule |
| --- | --- |
| Netflix activity | Count each supplied activity entry. |
| Crunchyroll activity | Count each supplied history entry. Preserve the source status and item format. |
| YouTube activity | Count each watch entry. Preserve search entries in History and CSV export. |
| Prime activity | Count content playback with positive recorded seconds and no positive deletion flag. |
| Recorded watch time | Sum supplied seconds from included Prime playback records. |
| Unknown duration | Count activity and playback records that supply no seconds. |
| Zero duration | Count playback records with exactly zero supplied seconds. |
| Movies and series | Count distinct title identities in the consumption measure. |
| Episodes | Count distinct source episode identities within each service. |
| Genres, devices, and languages | Count included activities with available values. |
| Rentals and purchases | Count the selected purchase records by `Offer Type`. |
| Purchase playback evidence | Count purchase records with included Prime playback for the same title identity in the filtered data. |

The service comparison labels Netflix activity entries, Crunchyroll history entries, YouTube watch entries, and Prime playback records with their respective units.
Watch Events, searches, purchases, trailers, promotions, and zero-duration records stay outside consumption totals.
Records with unknown duration or a positive deletion flag also stay outside Prime consumption totals.
An unavailable deletion flag remains unknown.
An unavailable title stays visible in Activity but does not become a distinct title.

Metadata runtime describes a title.
It does not supply recorded watch time.
Completion remains unknown.
Prime profile types distinguish adult and child activity without individual profile identifiers.
Purchase records supply counts without prices or spending totals.

UTC is the default display timezone.
The selected timezone governs Prime Video and YouTube calendar analysis.
Netflix and Crunchyroll calendar dates remain unchanged.
About this report shows complete selected coverage with dates in the display timezone.
Import preview dates remain in UTC.

## Title Identity And Automatic Analysis

Accepted TMDB identities join title history across services.
Unresolved titles retain source identities for each provider.
A series match joins series history without confirmation of episode identity.

Crunchyroll keeps source title identities without external title queries.
Episode rows group by the supplied collection and use the Crunchyroll watch ID for the distinct episode count.
Movies and theatrical specials use the watch ID for title identity so a renamed item keeps its history together.
The source has no season field.
The `Movie` format counts as a movie, `Episode` counts as series activity, and `Theatrical special` keeps an unknown shared media type.
The status text remains available as source evidence. Recorded watch time and completion remain unknown.

YouTube keeps source video and search identities without external title queries. Recorded watch time, completion, and movie or series classification remain unknown.

Prime source identities include the source classification.
A title without series evidence and a title with series evidence have different source identities.
These identities keep each enrichment checkpoint within its applicable source evidence.

The importer removes the `Season N` suffix and keeps the season number.
Hyphens stay inside the complete series name during local analysis.
In local analysis, combined titles have no episode identity.

For these names, enrichment uses the complete name and one title interpretation that divides the name at its first hyphen.
The matcher accepts an interpretation only when it has one exact series candidate and the other interpretation has none.
Conflicting interpretations stay in review.
An accepted episode interpretation supplies the episode name for counts and export.

After a Netflix or Prime Video import, the browser starts title analysis automatically with the current locale.
The generation request has no permission field.
The API rejects obsolete permission fields as unknown JSON properties.
The server owns the TMDB credential.
Imported search text, dates, profile data, and source rows do not enter external queries.

The Prime matcher accepts one exact normalized title candidate with the required media type.
Ambiguous candidates remain in review.
Absent candidates remain unmatched.

`make eval-prime-matcher` checks synthetic movie, series, episode, localized-title, punctuation, and negative cases.
Its precision and recall describe those fixtures only.

## Recommendations

Open **Recommendations** in `#app/viewing-history`. Choose an imported profile to narrow the titles offered for rating. The queue includes up to 15 recent, distinct titles or seasons with accepted identities. A shared account has one set of ratings. Selecting a profile changes the queue only.

Search can add a title from another service. Compare its type, year and TMDB ID before rating it. Enter a season number to use only that season's credits. A blank season selects the whole series.

**Find recommendations** starts credit lookups. After a rating changes, the open view updates the list automatically. Leaving the tab stops credit lookups.

The date filter applies to the top 12 results. It compares the first air date or release date to the UTC retrieval date. A missing date stays unknown. DYD has no streaming availability data.

### Identities and privacy

- DYD never converts activity, completion, rewatches or other profile labels into ratings. A separate private file holds up to 512 ratings per workspace. The key combines the media type, TMDB ID and season number. Zero means a whole work.
- All feedback suppresses that movie or series from future results. Mixed, Skip, Already watched and Hide have no score. Remove clears one entry. Provider replacement or deletion leaves explicit ratings intact. Workspace deletion removes the entire file.
- Exclusions use the complete current consumption history, independent of report filters and pagination. Accepted identities match across services. For unresolved Netflix, Prime Video and Crunchyroll titles, an exact case-insensitive label match after whitespace normalization also suppresses a candidate. This conservative check can hide a remake or miss a translated title. It never assigns an identity. YouTube records do not participate.
- A manual catalog search sends the typed query and locale to TMDB. The separate ranking request sends only catalog IDs, season numbers and locale through the existing server client. No ratings, source records or profile labels go to TMDB. Credits and results exist only for the request and the open view. No browser storage contains ratings.
- All endpoints require the current session and return `Cache-Control: no-store`. Use the existing origin and CSRF checks for POST. Send the current revision with every edit or ranking request. On a 409 the browser reads the current state and keeps unsent edits available for conflict resolution. The private file uses the `viewing-ratings-v1` contract and atomic replacement under a writer lease.

### Ranking policy

`production-credits-v1` uses up to 15 most recently edited positive or negative ratings. Loved contributes 1, Liked 0.5 and Disliked −1. The server groups evidence by TMDB person ID and normalized role. Repeated episode credits and job aliases count once per rated title or season and once per candidate. Original job names remain in each explanation.

| Role | Weight |
| --- | ---: |
| Source author, writer | 7 |
| Director | 6 |
| Producer | 5 |
| Editor | 3 |
| Sound director | 1 |

Each matching person and role contributes `weight × sum(rating values) / (1 + number of contributing ratings)`. Missing or unrecognized credits add nothing. For example, one loved title and one disliked title with the same writer cancel each other. One liked title with a different director contributes 1.5 points.

The server orders each person by the strongest absolute contribution, then by numeric ID. A request checks up to 12 filmographies. The server reserves three slots for negative evidence when both groups have enough entries. Unused places go to the other group. With no positive evidence the server skips filmographies.

The net score must be positive. Ties use descending release date and then ascending title identity. The score measures shared credits. It has no probability interpretation.

### Catalog coverage and evaluation

The server uses TMDB [movie credits](https://developer.themoviedb.org/reference/movie-credits), [series credits](https://developer.themoviedb.org/reference/tv-series-aggregate-credits), [season credits](https://developer.themoviedb.org/reference/tv-season-aggregate-credits) and [combined person credits](https://developer.themoviedb.org/reference/person-combined-credits). A series credit can include a single episode. A missing season never inherits series credits. A missing source or a source with no supported role appears in the coverage summary. The ranking has a 30-second deadline and uses the existing client retry and rate limits. A failed provider request stops the ranking.

Synthetic fixtures check identity, arithmetic, cancellation, exclusions, revision conflicts and account isolation. They cannot establish anime staff coverage or predictive quality. Before production use, confirm [TMDB terms and attribution](https://developer.themoviedb.org/docs/faq) and check role and season coverage against official credits with authorized access. Evaluate future explicit ratings against popularity and genre baselines, keeping each franchise on one side of the split. Report label coverage with precision and NDCG at the same cutoff. Studio affiliation, recurring teams and franchise resolution require separate evidence.

## Lifecycle And Privacy

Prime Video, Netflix, Crunchyroll, and YouTube generations remain independent.
A validated replacement becomes active atomically.
The active report remains available during import or enrichment.
A repeat of the same Prime archive bytes and selection creates no duplicate activity.
Repeating a Crunchyroll upload with the current revision and the same ordered rows keeps the same generation.
Crunchyroll keeps one active snapshot. The digest covers each source field and row order, including changes to the status text.
Enrichment keeps completed title checkpoints.
The browser resumes pending Prime analysis automatically after restart.
Cancellation removes pending data and preserves the active generation.
Canceling a Prime Video file transfer clears its pending generation before the next upload.
Provider deletion removes Prime records and title results.
Complete workspace deletion removes all provider data for the authenticated user.

Source files are removed after validation.
Private records remain inside the authenticated user workspace.
Logs, browser persistence, shared caches, and static artifacts exclude private records.
Route changes and sign-out cancel browser requests and remove private confirmation dialogs.

Filter values remain available through tab changes and automatic updates.
The workspace revalidates provider state and the report when the browser tab becomes visible or reconnects.
The browser keeps filters only in memory.
Route changes and sign-out remove the filters.
The browser supplies progress, cancellation, and retry without title-service names or setup prompts.
The browser shows a created generation before upload completes.
After an upload failure, the browser retrieves provider state and keeps cancellation available.

Prime persistence uses `prime-video-library-v2` and `prime-exact-title-matcher-v2`.
The provider rejects the previous experimental persistence format.
Remove previous experimental Prime data before the source archive import.
Import the source archive again to use the current format.

## HTTP And Export

All routes below require the existing TAuth session.
Mutations require the current Origin and CSRF authorization.

| Method | Resource | Result |
| --- | --- | --- |
| `GET` | `/api/providers/prime-video` | Provider state and configured capabilities |
| `POST` | `/api/providers/prime-video/generations` | Local import or automatic enrichment generation |
| `GET` | `/api/providers/prime-video/generations/{id}` | Current generation state |
| `PUT` | `/api/providers/prime-video/generations/{id}/archive` | Validated import preview |
| `PUT` | `/api/providers/prime-video/generations/{id}/selection` | Atomic activation of selected datasets |
| `DELETE` | `/api/providers/prime-video/generations/{id}` | Removal of pending generation data |
| `DELETE` | `/api/providers/prime-video` | Provider deletion with `delete-prime-video-provider` confirmation |
| `PUT` | `/api/providers/netflix/generations/{id}/profile-label` | Import label replacement |
| `GET` | `/api/providers/crunchyroll` | Current revision and active generation summary |
| `PUT` | `/api/providers/crunchyroll` | Atomic replacement with a validated `text/csv` upload |
| `DELETE` | `/api/providers/crunchyroll` | Provider deletion with `delete-crunchyroll-provider` confirmation |
| `GET` | `/api/providers/youtube` | Current revision and active generation summary |
| `PUT` | `/api/providers/youtube` | Atomic replacement with a validated `application/zip` upload |
| `DELETE` | `/api/providers/youtube` | Provider deletion with `delete-youtube-provider` confirmation |
| `GET` | `/api/viewing-history/recommendations` | Current ratings, revision, catalog capability and calibration queue |
| `POST` | `/api/viewing-history/recommendations/rating-edits` | Apply one `rating` with `id`, `season`, `title` and `value` at the supplied `revision`. Use `remove` to delete it. |
| `POST` | `/api/viewing-history/recommendations/title-searches` | Movie and series choices for an explicit `query` and `locale` |
| `POST` | `/api/viewing-history/recommendations` | Ranked unseen titles, coverage and signed credit explanations for the supplied `revision` and `locale` |
| `GET` | `/api/viewing-history` | Filtered report with separate activity and History title cursors |
| `GET` | `/api/viewing-history/export` | Complete filtered CSV |

Crunchyroll and YouTube GET and PUT return the current revision and a strong ETag. Use that quoted ETag in `If-Match` for replacement or deletion. The empty provider has revision `empty`.
The status endpoint reuses validated generation summaries for unchanged files.
The API returns HTTP 428 for a missing precondition, 412 for a stale revision, 409 while a writer holds the provider lease, and 422 for invalid input.

Report filters are `provider`, `timezone`, `start_date`, `end_date`, `title`, `title_id`, `kind`, `match_status`, and `media_type`.
Provider-filtered reports and CSV exports read only the selected provider. If Crunchyroll or YouTube history is unavailable, the workspace shows a service error and users can still select an available provider.
`limit` defaults to 100 and has a maximum of 200.
Activities use descending display dates and timestamps, then ascending source identities.
The `titles` collection groups all filtered records by title identity before pagination. Each record with an unavailable title gets its own group.
Each group follows the order of its latest activity and supplies that activity's display date in `latest_date`.
The `activities` count on a History title includes each matching source entry, including repeated viewing entries. Overview and its top titles use the consumption rules.
The browser paginates History titles with `titles_cursor`. It loads a group's entries with `title_id`, the current report filters, and the separate activity cursor. A provider-specific title reads only its provider and checks the generation against the parent report. An accepted cross-provider title uses the report's provider scope and revision.
Expanded entries show the episode name when the source or analysis provides one. Otherwise they show the source title.
Cursors bind to the collection, active source revision, and filters.
A cursor for a previous source revision returns HTTP 409 with `stale_cursor`.
Malformed cursors and cursors for different filters or collections return HTTP 400 with `invalid_query`.
The browser resets the title page and discards expanded entries when an active generation changes.
After `stale_cursor`, the browser retrieves provider state and the first report page.
Measures describe the complete filtered data rather than one page.

CSV export uses the same filters and includes every filtered source row.
It includes provider, counting unit, date precision, timezone, recorded seconds, source references, title identity, and match status.
It also retains playback flags, interval evidence, episode fields, selected playback details, and accepted metadata runtime.
The Crunchyroll source columns are `source_collection`, `source_format`, `source_status`, and `source_url`.
Select one provider for a separate CSV.
The catalog's **Data analysis** action and the analysis links on import pages open `#app/viewing-history`.
The obsolete `#app/netflix` route has no application handler.

## Validation Boundary

Use synthetic archives and deterministic TMDB responses for committed tests.
Use authenticated HTTP and automated browsers for acceptance.
Run `make eval-netflix-matcher`, `make eval-prime-matcher`, `make test-browser`, and `make ci`.
Keep private export acceptance limited to aggregate counts.
Local acceptance does not establish publication or production availability.

## Dashboard Datasets

The current report identity is `viewing-history-report-v4`.
The API and browser accept this identity only.
The provider enum includes `crunchyroll` and `youtube`. Crunchyroll records use the shared source fields `collection`, `format`, `status`, and `url`. YouTube watches supply the source `url` when a video link is available.
All chart datasets describe complete filtered consumption activity before pagination.

| Dataset | Measure |
| --- | --- |
| `media_types` | Count included activities by accepted or source-supported content type. |
| `monthly_media` | Count included activities by month and content type. |
| `genres` | Count included activities for each accepted genre. |
| `original_languages` | Count included activities for each accepted original language. |
| `genres_by_weekday` | Count included activities by weekday and accepted genre. |
| `genres_by_year` | Count included activities by year and accepted genre. |

Period datasets use `period`, `label`, and `count` fields.
Unknown content types remain explicit.
An activity with multiple genres contributes once to each supplied genre.
The dashboard identifies this overlap.
The yearly chart identifies partial date coverage.
The original-language chart excludes playback audio and subtitle languages.
The recorded watch time measure uses supplied Prime seconds only.

The browser applies service, title, date, content-type, and timezone filters automatically.
The `media_type` filter accepts `all`, `movie`, `series`, and `unknown`.
The same filter applies to reports, pagination, and CSV export.
The monthly chart shows a continuous period of up to 12 months.
Months with no activity have zero counts.
Charts include summaries and accessible data tables.
The dashboard supports keyboard controls and widths down to 320 pixels.
