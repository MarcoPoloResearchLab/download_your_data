# ISSUES

Entries record newly discovered requests or changes.

Read `AGENTS.md`, `.mprlab/POLICY.md`, `.mprlab/issues-md-format.md`, and relevant stack guides before implementing changes.

Format: `- [ ] [B042] (P1) {I007} Title`

## BugFixes

- [ ] [B001] (P1) {I002,I003} Calibrate definition-request classification before accepting semantic results
  Goal:
  Make definition analysis precise enough that accepted results can be used without treating broad semantic similarity as a definition request.

  Requirements:
  - Treat the current 5,903 accepted results and 20,262 review cases from 26,167 embedded messages as an uncalibrated baseline, not a completed classifier.
  - Build a deterministic labeled corpus covering explicit definitions, paraphrased definition requests, follow-up references, translations, pronunciation and usage requests, broad explanation requests, and unrelated negatives.
  - Keep retrieved candidates, accepted results, and review cases as distinct typed outcomes.
  - Do not promote unverified semantic-only matches into accepted results.
  - Record model identity, prefix identity, thresholds, and evaluation metrics in every audit artifact.
  - Commit only synthetic or deliberately anonymized evaluation data; never commit personal conversation content.

  Deliverables:
  - Reproducible classifier evaluation command and fixture.
  - Calibrated lexical and semantic thresholds with documented precision and recall.
  - Report output that clearly distinguishes accepted, rejected, and review results.

  Validation:
  - Achieve at least 95% precision and 90% recall on the labeled evaluation corpus.
  - Run the classifier against a private historical sample and record aggregate before-and-after counts without committing source text.
  - `make test`

- [ ] [B002] (P1) {I002,I003} Fail fast when definition-analysis inference is unavailable
  Goal:
  Report missing or incompatible configured inference before scanning an archive or starting report generation.

  Requirements:
  - Preflight semantic prototype embeddings before querying historical messages when semantic analysis is enabled.
  - Preflight the verifier model before querying historical messages when verification is enabled.
  - Return typed, actionable errors for an unavailable server, no loaded model, model mismatch, and dimension mismatch.
  - Include the configured endpoint boundary and an operator-owned remediation code without exposing conversation content or server credentials.
  - Propagate cancellation through readiness checks, archive queries, classification, and report writing.
  - Do not create partial report files when readiness fails.

  Deliverables:
  - Shared inference-readiness contract used by definition analysis and archive indexing.
  - Add integration coverage for each readiness failure through the authenticated HTTP entry point.
  - Bounded, paged archive scanning after readiness succeeds.

  Validation:
  - Verify that a missing model fails before archive queries or report creation through the authenticated HTTP entry point.
  - Verify that a ready deterministic inference server completes the same workflow.
  - `make test`

- [x] [B029] (P2) {F023} Keep title hints in Prime enrichment
  Goal:
  Source titles with different source classifications have different title identities.
  Expected: Each title keeps its applicable match evidence.
  Actual: A series match also accepted a title without series evidence.
  Requirements:
  - Include the source classification in the title identity.
  - Keep each checkpoint within that identity.
  Validation:
  - Verify both source orders through authenticated HTTP.
  - Run `make ci`.
  Implementation:
  - Added the source classification to each Prime title identity.
  Validation evidence:
  - `TestPrimeHTTPTitleHintsKeepAmbiguousMatchesSeparate` failed before the change and passed after the change.
  - Both source orders passed for series names and combined titles.
  - `make ci` passed after the final source change.

- [x] [B030] (P2) {F023} Keep hyphens in Prime series names
  Goal:
  Series names stay complete until one title interpretation supplies sufficient episode evidence.
  Expected: `The X-Files Season 1` keeps the series name `The X-Files`.
  Actual: The importer created the series `Files` and the episode `The X`.
  Requirements:
  - Keep the complete source name before enrichment.
  - Accept an episode split only through one exact title interpretation.
  - Keep conflicting interpretations in review.
  Validation:
  - Verify names, episode counts, and match outcomes through authenticated HTTP.
  - Run `make eval-prime-matcher`.
  - Run `make ci`.
  Implementation:
  - Kept the complete series name during local analysis.
  - Added exact title interpretation acceptance before episode assignment.
  - Changed Prime persistence and matcher identities to version 2.
  Validation evidence:
  - `TestPrimeHTTPHyphenatedNamesRequireUniqueInterpretation` failed before the change and passed after the change.
  - Hyphens with spaces, hyphens without spaces, and conflicting interpretations passed through authenticated HTTP.
  - CSV export kept confirmed episode evidence.
  - `make eval-prime-matcher` and `make ci` passed.

- [x] [B031] (P2) {F023} Remove shared report cursors after generation changes
  Goal:
  Pagination and automatic updates continue after a replacement becomes active.
  Expected: The report shows the completed generation.
  Actual: A cursor for the previous generation caused HTTP 400 and stopped automatic updates.
  Requirements:
  - When an active generation changes, remove both cursors.
  - After a revision conflict, retrieve provider state and the first report page.
  Validation:
  - With cursors for both report collections, complete enrichment.
  - Verify the result through HTTP and an automated browser.
  - Run `make ci`.
  Implementation:
  - Added HTTP 409 `stale_cursor` for revision conflicts.
  - Removed both cursors after activation and retrieved the first page after a revision conflict.
  Validation evidence:
  - `TestMediaHTTPReportsRevisionConflictsForBothCursors` failed before the change and passed after the change.
  - The browser completed enrichment with both cursors and showed the first page after a real HTTP 409 response.
  - `make ci` passed after the final source change.

- [x] [B032] (P2) {F023} Keep viewing history form values
  Goal:
  Entered values stay available through tab changes and automatic updates.
  Expected: Form drafts keep the import label through preview and filter values through automatic updates.
  Actual: The browser removed these values during render.
  Requirements:
  - Keep labels, files, dataset selections, and filter values in form drafts.
  - When the route changes or the user signs out, remove private form drafts.
  Validation:
  - Verify form values through preview, tab changes, and enrichment updates in an automated browser.
  - Run `make ci`.
  Implementation:
  - Added form drafts for labels, files, dataset selections, and filter values.
  - Removed private form drafts on route changes and sign-out.
  Validation evidence:
  - `TestMediaBrowserWorkspaceContract/drafts` failed before the change and passed after the change.
  - Preview, tab changes, and automatic updates kept the entered values.
  - The browser imported the file with its label after an automatic update.
  - Route navigation removed the private form draft.
  - `make ci` passed after the final source change.

- [x] [B033] (P2) {F023} Show the pending import after upload failure
  Goal:
  Cancellation stays available after generation creation succeeds and archive upload fails.
  Expected: The user can cancel the pending import and submit another archive.
  Actual: HTTP 413 hid the pending generation and later imports returned HTTP 409 until reload.
  Requirements:
  - Keep each created generation in browser memory.
  - After a failed mutation, retrieve provider state.
  Validation:
  - Reject an upload in an automated browser.
  - Cancel its pending generation.
  - Import another archive without reload.
  - Run `make ci`.
  Implementation:
  - Showed each created generation before upload completion.
  - Retrieved provider state after failed mutations.
  Validation evidence:
  - `TestMediaBrowserWorkspaceContract/upload-recovery` failed before the change and passed after the change.
  - After HTTP 413, the browser canceled the pending generation and imported another archive without reload.
  - `make ci` passed after the final source change.

- [x] [B034] (P2) {F024} Analyze Netflix when Prime selection fails
  Goal:
  A Prime selection failure does not stop Netflix title analysis.
  Expected: Netflix analysis completes while Prime selection requests fail.
  Actual: Each Prime selection error exits before the Netflix analysis step.
  Requirements:
  - Report Prime transition errors through the existing analysis notice.
  - Continue Netflix analysis after a Prime selection or resume error.
  - Keep cancellation and automatic Prime selection available.
  - Stop canceled browser requests.
  Validation:
  - Reproduce the failure through the shared browser workspace before production edits.
  - Reject Prime selection requests and verify complete Netflix chart results.
  - Verify the error notice and Prime cancellation control.
  - Run `make ci` after the final code change.
  Evidence:
  - `TestMediaBrowserWorkspaceContract/selection-failure` failed before the production change and passed after the change.
  - Netflix analysis completed while Prime selection requests returned HTTP 503.
  - The browser showed the analysis error notice and the Prime cancellation control.
  - `make ci` passed after the final code and test changes.

- [x] [B035] (P2) {F024} Show the correct weekday in chart tooltips
  Goal:
  Weekday chart tooltips identify the selected bar and its count.
  Expected: A pointer inside the Monday bar shows Monday data.
  Actual: A pointer near the Monday bar edge shows Tuesday data.
  Requirements:
  - Use the containing category for bar chart pointers.
  - Keep the nearest-point behavior for line and area charts.
  - Keep pointer positions within the available chart categories.
  Validation:
  - Reproduce the incorrect weekday through the browser before production edits.
  - Verify bar labels and counts at desktop and mobile widths.
  - Verify that monthly line charts keep their existing pointer behavior.
  - Run `make ci` after the final code change.
  Evidence:
  - `TestMediaBrowserWorkspaceContract/chart-inspection` showed Tuesday data inside the Monday bar before the production change.
  - The corrected browser test passed at 1440px and 320px viewport widths.
  - The browser showed Monday, Tuesday, and Sunday counts of 1, 2, and 0.
  - The monthly line chart kept its February counts of 0 and 117.
  - `make ci` passed after the final code and test changes.

## Improvements

- [!] [I017] (P1) Adopt the current shared authentication contract
  Goal: Download Your Data uses the current shared configuration and protected request transport.
  Requirements:
  - Preserve configured origins, Google identifiers, tenant identity, and session endpoints.
  - Generate the provider map for server and Pages configuration.
  - Use shared session recovery for protected requests.
  - Preserve anonymous guides, workspace isolation, and mutation authorization.
  Validation:
  - Confirm failing HTTP and browser regressions before production edits.
  - Verify login, restoration, recovery, logout, and responsive behavior through the real application.
  - Run native CI after the last source change.
  - Record final candidate, cache transition, publication, and real provider gates.
  Preparation:
  - The serializer supplies the provider map to both API and Pages configuration.
  - Protected requests use shared recovery and authorization-before-domain-work mutation replay.
  - Four browser flows passed across two viewport widths and both origin configurations.
  - Existing browser suites passed with controlled Google and nonce responses.
  - Final B069 candidate `768f25936497c5aabd426197d21c2100b6e5d9a1` passed native CI, four auth flows, and both existing browser suites.
  Blocked: Maintenance preparation, publication, and real Google acceptance remain open.

- [ ] [I004] (P1) {I003} Establish a retrieval-quality and completeness gate
  Goal:
  Prove that local hybrid search finds relevant conversations and suppresses unrelated semantic matches before the browser depends on it.

  Requirements:
  - Build a deterministic search evaluation corpus covering exact terms, paraphrases, negatives, date filters, archive filters, multiple excerpts, and conversation aggregation.
  - Bind every index and query to the same provider, endpoint boundary, model identity, dimensions, document prefix, query prefix, builder version, and corpus policy.
  - Reject mixed or mismatched vector identities instead of selecting a nearby configuration.
  - Require every eligible searchable message to be indexed or carry a typed exclusion reason.
  - Keep thresholds model-specific and versioned; do not reuse a threshold after identity or corpus-policy changes.
  - Keep private conversation text out of committed evaluation fixtures and logs.

  Deliverables:
  - Repository-native `make eval-search` gate with deterministic inference.
  - Coverage audit reporting eligible, indexed, excluded, stale, and failed document counts.
  - Versioned ranking and cutoff configuration with an explainable evaluation report.

  Validation:
  - Every positive fixture returns its expected conversation in the top five.
  - Explicit negative fixtures remain below the accepted semantic cutoff.
  - Eligible-document coverage is 100% before a generation can become ready.
  - `make eval-search`

- [ ] [I012] (P1) {F010} Make Pages the canonical anonymous guide frontend
  Goal:
  Publish the provider catalog and every provider guide as the canonical static browser surface while keeping all data-analysis routes behind the shared authenticated application boundary.

  Requirements:
  - Replace the Pages download landing page and embedded-frontend ownership split with one repository-owned static frontend artifact.
  - Keep `#catalog`, `#guide/{provider}`, Credits, and privacy content fully usable without a Download Your Data session.
  - Replace `#provider/{provider}` with `#app/{provider}` as the sole current data-analysis route; do not retain an alias or redirect.
  - Render the public catalog and guides from one strict provider registry with the current localized copy, exact first-party action links, local icons, and one reviewed screenshot per instruction step.
  - Keep provider application code in the public artifact but make zero protected API requests until the shared `mpr-ui` lifecycle reports authenticated.
  - Add the tracked `/config-ui.yaml`, `mpr-ui-config.js`, literal `mpr-ui@latest` bundle marker, shared user control, startup reconciliation, and auth transition contract without app-owned authentication code.
  - Render and seal the Pages artifact locally; do not use GitHub Actions as the publishing mechanism.

  Deliverables:
  - Canonical anonymous Pages catalog and guide routes plus authenticated application routes.
  - Validated static artifact, public runtime profile, CSP, responsive MPR styling, and real-browser coverage.
  - Removed embedded-product and download-landing frontend paths in the same forward change.

  Validation:
  - Fresh signed-out browser coverage proves every guide is readable and makes zero protected application API requests.
  - Static scans reject secrets, deployment-only values, MPRLab version pins, direct `tauth.js`, manual `tauth-*` wiring, and obsolete provider application routes.
  - Wide and narrow browser coverage proves public and authenticated layouts remain compact, keyboard-operable, and free of overflow.
  - `make test-browser`
  - `make ci`

## Maintenance

- [ ] [M412] (P2) Normalize the managed governance documents
  Goal:
  The managed governance documents differ from the current normalizer output.

  Requirements:
  - Normalize `.mprlab/AGENTS.DOCKER.md`.
  - Normalize `.mprlab/AGENTS.PY.md`.
  - Normalize `.mprlab/POLICY.md`.
  - Normalize `.mprlab/issues-md-format.md`.
  - Review each managed change before it is accepted.

  Validation:
  - Run the MPR Lab normalizer with `--check`.
  - Run `git diff --check`.

- [ ] [M400R] (P2) Backlog hygiene and archive
  Goal:
  Keep the issue tracker reliable, readable, and focused on active work while preserving resolved history in the appropriate archive.

  Requirements:
  - Cadence: run weekly during active development and before each release cut.
  - Validate section names, identifier prefixes, recurrence suffixes, priority markers, dependencies, and duplicate IDs against the current `issues-md-format.md`.
  - Reconcile stale statuses, duplicate issues, broken references, obsolete instructions, and entries filed under the wrong section.
  - Before archival, update source documents with durable results from each resolved non-recurring issue.
  - Preserve the complete issue entry and its ID in the repository archive.
  - Update README.md, ARCHITECTURE.md, PRD.md, and any related documentation with the results of completed issues, if their results materially change the details or procedures present.
  - Keep active, blocked, planning, and recurring entries visible in `ISSUES.md`.

  Deliverables:
  - Normalized `ISSUES.md` structure and statuses.
  - Updated archive with complete entries removed from the active tracker.
  - A short `Last run:` note summarizing the cleanup and any follow-up issues filed.

  Validation:
  - Re-read `ISSUES.md` after edits and confirm every issue is under the right section with a unique section-aware ID.
  - Confirm recurring entries remain open and keep the `R` suffix.
  - Confirm no active, blocked, recurring, or planning work was archived.

  Last run:
  - 2026-07-30: audited all 74 backlog entries against issues-md-format.md. Fixed M409 title line formatting, corrected invalid dependency cross-references on B008, B014, and M410, and moved 42 completed non-recurring issues to .mprlab/ISSUES_ARCHIVE.md, leaving 32 active, blocked, and recurring entries in ISSUES.md.
  - 2026-09-18: archived ten closed issues, renumbered six colliding IDs, and kept 32 active entries visible.

- [ ] [M401R] (P2) Polish open issues
  Goal:
  Keep unresolved work executable by making each open issue concrete, ordered, and testable.

  Requirements:
  - Cadence: run weekly during active development and before handing a repo to automated execution.
  - Review every unresolved non-recurring issue for missing context, dependencies, repro steps, acceptance criteria, and validation expectations.
  - Make priorities concrete and ensure each open issue has actionable deliverables.
  - Merge duplicate open issues or add explicit dependency links when separate entries must remain.
  - Do not close or implement issues as part of this polish pass unless that work is separately requested.

  Deliverables:
  - Open issues with enough detail for a person or agent to execute without rediscovery.
  - New or updated dependency markers where ordering matters.
  - A short `Last run:` note listing the number of issues polished and any blockers found.

  Validation:
  - Sample the open entries after the pass and confirm each has clear next actions and validation expectations.
  - Confirm no recurring runbook was marked complete.
  - Confirm duplicates were merged or explicitly cross-referenced.

  Last run:
  - 2026-07-15: polished four existing feature issues, added eight focused open follow-ups, and found no external blocker beyond each issue's recorded dependencies.

- [ ] [M402R] (P2) Architecture and policy review
  Goal:
  Catch architecture, policy, and workflow drift before it becomes hidden maintenance debt.

  Requirements:
  - Cadence: run monthly, before large refactors, and after major framework or runtime changes.
  - Review the codebase, docs, and workflow against `AGENTS.md`, `POLICY.md`, stack guides, and the current architecture notes.
  - Look for drift from forward-only contracts, edge-validation boundaries, smart-constructor usage, testing policy, and module ownership.
  - Classify each finding by its requested outcome. Record concrete scope, priority, and validation.
  - Close the pass with a no-action note only when the review finds no actionable drift.

  Deliverables:
  - Correctly classified issues for each actionable architecture or policy drift finding.
  - Updated notes on areas reviewed and areas intentionally left unchanged.
  - A short `Last run:` note with the review scope and outcome.

  Validation:
  - Confirm every finding is represented as an issue with owner-readable context and validation criteria.
  - Confirm no implementation changes were mixed into the review runbook unless separately requested.
  - Confirm all recurring runbooks remain open.

  Last run:
  - 2026-07-30: reviewed codebase, docs, and workflows against AGENTS.md, POLICY.md, and stack guides (Go, Frontend, Git). Confirmed forward-only contract compliance, edge-validation boundaries, smart constructor usage, JS @ts-check enforcement, and single executable contract across all components. Found no actionable drift.

- [ ] [M403R] (P1) Dependency and security audit
  Goal:
  Keep third-party dependencies, runtime versions, and security-sensitive configuration within the current supported contract.

  Requirements:
  - Cadence: run weekly for active apps and before each release cut.
  - Inspect package managers, lockfiles, language toolchains, container bases, and generated clients for known vulnerabilities or stale direct dependencies.
  - Review auth, secret, CORS, CSP, SQL, network, and service-authorization configuration for drift from the current contract.
  - Prefer current supported dependencies; do not add compatibility shims for obsolete dependency behavior.
  - File each actionable vulnerability, unsupported runtime, or security-contract gap under its outcome-based issue section.

  Deliverables:
  - Documented audit commands or data sources used for the pass.
  - Updated issues for each actionable dependency or security finding.
  - A short `Last run:` note with clean result or follow-up issue IDs.

  Validation:
  - Rerun the repository-native audit, lint, or dependency checks used for the pass.
  - Confirm every finding is either filed, fixed under a separate issue, or explicitly marked not applicable with evidence.
  - Confirm no secrets or private payloads were written into the tracker.

- [ ] [M404R] (P1) CI, release, and artifact health
  Goal:
  Keep the repository's validation, release, publication, and generated artifact surfaces trustworthy.

  Requirements:
  - Cadence: run before every release, publish, or deploy, and weekly for critical services.
  - Verify repository-native CI, lint, format, coverage, release, publish, Docker image, Pages, and artifact workflows still match the documented contract.
  - Check generated artifacts, release tags, published images, and Pages outputs for source-to-public drift.
  - File concrete follow-up issues for failing gates, stale artifacts, missing release prerequisites, or undocumented workflow changes.
  - Do not perform production deployment from this runbook unless the operator explicitly requests that deployment.

  Deliverables:
  - Recorded gate status and artifact surfaces inspected.
  - Follow-up issues for each reproducible CI, release, publish, or artifact drift problem.
  - A short `Last run:` note with commands run and any skipped surfaces.

  Validation:
  - Use repository-native `make` targets or documented release helpers for checks.
  - Confirm release and deployment ownership boundaries remain separate.
  - Confirm public or published artifacts match the intended source revision when that surface is inspected.

- [ ] [M405R] (P1) Code contract and static hygiene
  Goal:
  Keep source contracts explicit, current, and statically guarded against policy drift.

  Requirements:
  - Cadence: run monthly and before large refactors.
  - Scan for dead code, unused exports, duplicated literals, silent fallbacks, legacy aliases, compatibility reads, and zero-but-invalid domain states.
  - Check static analysis, coverage, schema, and contract guards that are supposed to prevent drift.
  - File each concrete violation under its outcome-based issue section.
  - Keep the current canonical contract only; do not preserve obsolete behavior unless a product requirement explicitly says so.

  Deliverables:
  - Issue entries for each actionable static hygiene or contract violation.
  - Notes on static tools, searches, and contract guards used during the pass.
  - A short `Last run:` note with clean result or follow-up issue IDs.

  Validation:
  - Rerun the relevant static checks, contract tests, or repository searches used to identify drift.
  - Confirm every finding has a narrow follow-up issue and does not duplicate existing backlog work.
  - Confirm no implementation changes were mixed into the audit unless separately requested.

- [ ] [M406R] (P1) Production drift and health
  Goal:
  Detect when production, public, or scheduled runtime state has drifted from the intended repository contract.

  Requirements:
  - Cadence: run weekly for deployed services and after each publish or deploy.
  - Compare current source, runtime configuration, published images, public routes, scheduled jobs, and health checks for drift.
  - Inspect real operator-facing surfaces rather than assuming merged source is deployed.
  - File follow-up issues for stale images, stale Pages output, missing routes, failed monitors, invalid production config, or undocumented runtime differences.
  - Stop before production deploy or destructive operator actions unless the operator explicitly requests them.

  Deliverables:
  - Recorded source revision, public artifact, route, image, or health surfaces inspected.
  - Follow-up issues for each source-to-runtime drift finding.
  - A short `Last run:` note with evidence links or commands used.

  Validation:
  - Verify inspected production or public surfaces directly where access is available.
  - Confirm any deploy-required finding is filed with the exact publish/deploy boundary and owner.
  - Confirm no production state was changed by the audit unless explicitly requested.

- [ ] [M407R] (P2) Documentation and runbook hygiene
  Goal:
  Keep durable documentation and runbooks aligned with the current behavior users and operators actually rely on.

  Requirements:
  - Cadence: run before release cuts and after merge bursts that change user-facing or operator-facing behavior.
  - Review README, ARCHITECTURE, PRD, CHANGELOG, docs, runbooks, setup guides, and local workflow notes for stale behavior or missing new contracts.
  - Update docs when closed issues changed durable behavior, public APIs, operator workflows, release semantics, or deployment expectations.
  - Remove or rewrite stale instructions instead of preserving obsolete alternatives.
  - File separate issues for documentation gaps that require product or implementation decisions.

  Deliverables:
  - Updated documentation or filed follow-up issues for each gap.
  - A short `Last run:` note listing docs inspected and changes made.
  - Cross-references from archived issue history to durable docs when useful.

  Validation:
  - Check links, command names, paths, and public contract descriptions touched by the pass.
  - Confirm docs describe the current canonical path only.
  - Confirm issue archive and active tracker references remain consistent.

- [ ] [M408] (P1) {F005} Retire the abandoned standalone ChatIndex checkout
  Goal:
  Remove the obsolete local project boundary after the first target-owned release proves complete parity.

  Operator decision 2026-09-05:
  The operator approved local removal before F005 release acceptance, after a documentation review.
  This decision replaces the release prerequisite for local removal only.
  Both `/Users/tyemirov/Development/chatIndex` and `/Users/tyemirov/Development/chatindex-0.1.1` moved to Trash with all their data.
  F001 through F005, B001, B002, and I004 remain open.
  This issue retains the independent validation and external-reference checks below.

  Local removal result 2026-09-05:
  - The retained folders are `/Users/tyemirov/.Trash/chatIndex-retired-2026-09-05` and `/Users/tyemirov/.Trash/chatindex-0.1.1-retired-2026-09-05`.
  - File counts and byte totals stayed unchanged.
  - `chatIndex` contains 1,843 files and 2,851,939,660 bytes.
  - `chatindex-0.1.1` contains 48 files and 188,334 bytes.
  - The original paths are absent. No data moved into the DYD repository.
  - Active DYD source, scripts, build files, and documentation contain no ChatIndex dependency.
  - The focused engine and OpenAI HTTP tests passed with the original paths absent.
  - Full `make ci`, external automation inspection, and F005 release acceptance remain open.

  Commands completed after local removal:
  ```bash
  go test ./internal/exportformat ./internal/ingest ./internal/store ./internal/normalize ./internal/embedding ./internal/retrieval ./internal/intent ./internal/report -count=1
  go test ./internal/httpapi -run '^TestOpenAI' -count=1
  ```

  Requirements:
  - Confirm the target release owns every maintained engine, browser workflow, fixture, report, and validation capability required by the current authenticated web contract without a filesystem or module dependency on the standalone checkout.
  - Search active local documentation and automation for references to the old directory or a nonexistent remote repository and remove them at their owning source.
  - Identify databases, vectors, exports, and reports under the standalone directory for explicit operator disposition; do not silently delete or copy personal data.
  - Remove `/Users/tyemirov/Development/chatIndex` only after explicit operator approval for that destructive step.
  - Do not create `MarcoPoloResearchLab/chatindex` or any replacement compatibility repository.

  Deliverables:
  - Evidence that the target repository passes independently of the standalone checkout.
  - Operator-approved disposition of non-source data.
  - Removed standalone checkout and stale external references.

  Validation:
  - Run target `make ci` with the standalone path unavailable.
  - Search confirms the target has no runtime, build, test, or documentation dependency on the old path or repository.
  - `git status --short`

- [!] [M409] (P1) {F005,F008,I009,F011} Retire the abandoned standalone Netflix checkout
  Goal:
  Remove the obsolete Netflix project boundary after the authenticated target release proves complete browser parity.

  Requirements:
  - Confirm the target owns viewing-history validation, import, analytics, TMDB enrichment, matching outcomes, cache, dashboard, CSV export, fixtures, and validation without the standalone checkout.
  - Prove the released target artifact runs without a module, subprocess, HTTP, build, test, documentation, or filesystem dependency on the source repository.
  - Inspect `/Users/tyemirov/Development/netflix` for untracked or private runtime data and record explicit operator disposition without printing or copying personal content.
  - Do not import or preserve `netflix_cache.sqlite` as a target artifact.
  - Remove `/Users/tyemirov/Development/netflix` only after explicit operator approval for that destructive action.
  - Do not retain or create a compatibility repository, package, binary, service, or redirect for the old boundary.

  Deliverables:
  - Target release and parity evidence tied to the incorporated source revision.
  - Operator-approved disposition of any non-source data.
  - Removed standalone checkout and stale owning-source references.

  Validation:
  - Run target `make ci` and artifact smoke with the standalone path unavailable.
  - `go list -m all` and repository search find no dependency on `github.com/tyemirov/netflix` or the old checkout.
  - `git status --short`

  Blocked: F005 has not produced the required target-owned release; the tracked nonempty source cache has no operator disposition, and destructive checkout removal has not received explicit approval.

## Features

- [ ] [F001] (P1) {I001,I002,F010} Add the user-owned OpenAI archive generation lifecycle
  Goal:
  Accept an OpenAI data-export ZIP and atomically build one active conversation-search generation for the authenticated user.

  Requirements:
  - Integrate the repository-owned conversation archive engine directly instead of invoking its CLI.
  - Define `POST /api/providers/openai/generations`, `PUT /api/providers/openai/generations/{generationID}/archive`, `GET /api/providers/openai`, and `GET /api/providers/openai/generations/{generationID}/events` as the canonical create, upload, snapshot, and progress contract.
  - Protect every route with the shared TAuth session and resolve all provider state beneath the authenticated user's OpenAI workspace.
  - Validate request, upload, ZIP, and OpenAI-export boundaries once and return typed payloads and errors.
  - Use a closed persisted state machine: `receiving`, `validating`, `importing`, `indexing`, `ready`, or `failed`.
  - Allow one building generation per user and reject conflicting creation or upload requests within that user workspace.
  - Enforce centralized limits for compressed bytes, the recognized conversation entry, entry count, compression ratio, inference batch size, and working-disk use.
  - Reject malformed, encrypted, ambiguous, or duplicate conversation payloads and never extract arbitrary ZIP paths.
  - Preflight the configured server-owned inference boundary before expensive import or indexing work.
  - Store SQLite and vector artifacts under a private user- and generation-owned staging directory.
  - Activate a generation only after import, index-identity, and eligible-document completeness checks pass.
  - Remove the source ZIP and transient extraction data after the reader closes on success or failure.

  Deliverables:
  - Typed provider, generation, progress-event, capabilities, and error payloads.
  - User-scoped persisted job repository and bounded background worker.
  - User-scoped atomic active-generation pointer and private staging layout.

  Validation:
  - Black-box HTTP test with a synthetic OpenAI export and deterministic embedding server.
  - Failure test proving an incomplete generation never becomes active.
  - Security tests for oversized, malformed, encrypted, ambiguous, and traversal-shaped archives.
  - Cancellation and client-disconnect tests proving work and temporary files are bounded.
  - Two-user tests prove generations, events, files, active pointers, and failures cannot cross user boundaries.

- [ ] [F002] (P1) {F001,I012} Add the authenticated OpenAI upload and indexing experience
  Goal:
  Open the existing public OpenAI guide and a distinct authenticated OpenAI application with ZIP upload, progress, failure, and replacement states.

  Requirements:
  - Keep OpenAI in every locale's anonymous guide registry and expose `#app/openai` as its sole data-analysis route.
  - Wait for the shared `mpr-ui:auth:authenticated` lifecycle before making the first OpenAI API request.
  - Use checked ES modules, validated API payloads, `credentials: include`, and the exact production API origin from the selected profile.
  - Keep application styles, scripts, fonts, icons, screenshots, and charts in the sealed Pages artifact; load every MPRLab library through the literal `@latest` contract.
  - Render one authoritative workflow state and emit intent-specific events.
  - Display backend-owned upload bytes, generation progress, readiness, and actionable inference errors without simulated timers.
  - Run an inference readiness check before asking the user to upload a large archive.
  - Explain exactly which message text reaches the configured inference endpoint and that attachments do not.
  - Support keyboard operation, accessible status announcements, retry, and explicit replacement confirmation.
  - Clean up object URLs, event streams, pending requests, and all app-owned OpenAI state on shared-shell sign-out.
  - Never add an OpenAI-specific Download Your Data login, tenant, session, cookie, or auth-state check.

  Validation:
  - Playwright coverage of shared authentication, upload, progress, failure, and ready states through the real stack.
  - Playwright coverage of keyboard flow, accessible announcements, replacement confirmation, reconnect, and retry.
  - Browser-network coverage proves the public OpenAI guide makes no protected request and the application waits for authenticated lifecycle evidence.
  - One authenticated browser opens Netflix and OpenAI without a second login action.

  Progress 2026-07-29: OpenAI now appears directly in the provider catalog as a guide-only surface in every supported locale. The guide follows OpenAI's current signed-in export flow, links to the official help article, and has real-browser contract coverage. F002 remains open for the shared-authenticated upload, indexing, progress, failure, and replacement experience.

- [ ] [F003] (P1) {F001,F002,I004} Add hybrid semantic conversation search
  Goal:
  Search the active OpenAI archive by meaning and exact terms with conversation-level results.

  Requirements:
  - Define `POST /api/providers/openai/search` as a protected, validated, cancellable query contract against exactly one active ready generation owned by the authenticated user.
  - Default to hybrid retrieval over that user's active ready generation.
  - Support bounded query text, date, archive, result-limit, and excerpt-count filters through typed requests.
  - Return stable conversation IDs, titles, timestamps, archive state, scores, match reason, and supporting excerpts.
  - Use deterministic ordering and a stable continuation cursor when the result cap is reached.
  - Return typed `not_ready`, `inference_unavailable`, `model_mismatch`, `invalid_query`, and `canceled` failures.
  - Keep advanced ranking details hidden unless requested.
  - Never write query text or returned excerpts to logs, browser persistence, or another user's cache.

  Validation:
  - Black-box search test with known lexical and semantic results.
  - Playwright coverage of query, filters, results, empty state, and failure state.
  - Contract tests for query limits, cancellation, deterministic ordering, pagination, and inference-identity mismatch.

- [ ] [F004] (P1) {F001,F002,F003} Complete user-owned replacement, restart, and deletion contracts
  Goal:
  Make each user's OpenAI archive lifecycle safe across replacement, interruption, restart, and deletion.

  Requirements:
  - Keep the authenticated user's active generation searchable while that user's replacement generation builds.
  - Persist progress checkpoints and resume an interrupted build without dual reads or duplicate vector rows.
  - Reconcile receiving, building, failed, and orphaned staging directories within each user workspace at startup.
  - Commit generation readiness and the active pointer in one transaction, then delete the obsolete generation after successful activation.
  - Keep one user/provider generation lease so concurrent servers or jobs cannot mutate the same library.
  - Replay ordered server-sent events after reconnect without duplicating state transitions.
  - Expose explicit cancellation for a building generation and explicit confirmation for full provider deletion.
  - Treat a changed model, endpoint boundary, dimensions, prefix, builder version, or corpus policy as a new generation identity that requires reindexing.
  - Delete every database, WAL/SHM file, vector, cache, source archive, and temporary upload on library deletion.
  - Never log conversation content or search queries.

  Validation:
  - Black-box restart, failed replacement, successful replacement, and complete deletion scenarios.
  - Crash-point tests around checkpoint, readiness, active-pointer commit, and obsolete-generation cleanup.
  - Concurrency test proving a second server or builder cannot mutate the same user's active library while independent users can progress safely.
  - Filesystem audit proving canceled, failed, replaced, and deleted generations leave no private payload behind.
  - Cross-user tests prove deletion and restart reconciliation never traverse another user's workspace.

- [ ] [F005] (P1) {B001,B002,F004,F011,I012} Publish the first canonical authenticated web release
  Goal:
  Deliver the anonymous static guide frontend and shared-authenticated provider applications as one repository-owned web release.

  Requirements:
  - Seal one GitHub Pages artifact containing the anonymous catalog, provider guides, authenticated application bundle, and public browser configuration.
  - Build and publish one Go API container containing the provider services and current server-owned inference boundary.
  - Declare one Download Your Data TAuth tenant, exact session and refresh cookies, gateway route, persistent storage mount, health check, and runtime assets beneath `.mprlab/deploy/`.
  - Use the literal `mpr-ui@latest` contract and the production profile's exact frontend, API, TAuth, OAuth, cookie, CORS, proxy, and storage values.
  - Keep `make release`, `make publish`, and user-owned `make deploy` as separate zero-argument contracts; use the sibling gateway plan targets for non-mutating proofs.
  - Remove the macOS application archive, end-user operator commands, embedded browser application, loopback-only production contract, and Pages download landing page in the same forward change.
  - Do not publish personal archives, databases, vectors, reports, caches, runtime secrets, or private deployment inventory.

  Definition-analysis handoff:
  The repository owns `internal/intent` and `internal/report`, but the authenticated application does not expose these capabilities.
  B001 owns classifier quality. B002 owns inference readiness. F005 owns their authenticated delivery.
  - Before implementation, define the HTTP routes, request schemas, report schemas, and browser actions for definition analysis.
  - Use the authenticated user's active OpenAI generation as the input.
  - Provide accepted, review, and audit reports through authenticated downloads.
  - Preserve CSV and JSON output requirements from the incorporated report engine.
  - Verify classification and downloads through HTTP and browser integration tests with synthetic data.
  - Verify that another user cannot read, generate, or delete these reports.
  - Include these reports in workspace deletion and release acceptance.

  Deliverables:
  - Reproducible Pages and container artifacts tied to one source revision and manifest.
  - Complete app-owned deployment bundle and exact non-secret production profile.
  - User documentation for public guides, shared sign-in, provider upload, privacy, export, replacement, and workspace deletion.
  - Real local TAuth/provider stack and non-mutating release and deployment validation.

  Validation:
  - Black-box release smoke covers public guides, shared authentication, health, capabilities, Netflix, OpenAI, restart, replacement, cross-user isolation, and deletion.
  - Browser tests prove anonymous guide access, one login across provider applications, session restoration, and shared-shell sign-out.
  - Clean sealed gateway release, publish, and deploy plans.
  - `make ci`
  - `make release`

- [ ] [F010] (P1) {P006} Introduce the shared TAuth user and workspace boundary
  Goal:
  Give every data-analysis provider one authenticated Download Your Data user without creating provider-specific login or session systems.

  Requirements:
  - Use one app-owned `/config-ui.yaml`, one Download Your Data TAuth tenant, and the documented `mpr-ui:auth:*` lifecycle for every provider application.
  - Construct one current published TAuth session validator at backend startup from the exact deployment profile.
  - Convert validated tenant and user IDs into one immutable `AuthenticatedUser` domain value at the HTTP boundary.
  - Protect provider capabilities, snapshots, uploads, events, analytics, records, searches, exports, replacement, cancellation, and deletion with the TAuth session.
  - Require every protected service and repository operation to receive the authenticated user explicitly.
  - Scope storage, active pointers, generation IDs, caches, leases, events, exports, and deletion to `(user, provider)`.
  - Return `401` for an absent or invalid session and the canonical not-found response for an authenticated cross-user resource lookup.
  - Keep app code out of login, restoration, refresh, logout, credential exchange, cookie, storage, token, claim, and auth-status ownership.
  - Add one authenticated full-workspace deletion operation without attempting to delete the TAuth account.

  Deliverables:
  - Typed authenticated-user boundary, authorization middleware, user-scoped repositories, and complete workspace deletion.
  - Real local TAuth stack and two-user black-box authorization fixture.
  - Production profile schema containing every required origin, cookie, OAuth, CORS, proxy, port, storage, user-limit, and secret-reference literal, with unavailable inference capabilities rejected rather than inferred.

  Validation:
  - Unauthenticated protected routes return `401`.
  - A real TAuth session unlocks every provider through the same user identity.
  - Two test users cannot read, mutate, stream, export, or delete one another's resources.
  - Browser coverage proves no protected request occurs before `mpr-ui:auth:authenticated`, reload restores the workspace, and shared-shell sign-out clears app-owned state.
  - `make test`
  - `make test-browser`
  - `make ci`

- [ ] [F011] (P1) {F010,I012,F006,F007,F008} Move Netflix analysis into the authenticated user workspace
  Goal:
  Preserve the complete Netflix application while making every artifact and operation belong to the authenticated Download Your Data user.

  Requirements:
  - Replace the process-global Netflix workspace with a bounded user-scoped workspace registry and explicit user/provider repositories.
  - Keep current CSV validation, generation states, analytics, TMDB consent, matching, progress, export, replacement, cancellation, and deletion semantics.
  - Resolve every generation beneath the authenticated user's Netflix root; an opaque generation ID must never cross a user boundary.
  - Scope TMDB cache entries, checkpoints, leases, active pointers, and streamed exports to the user.
  - Keep raw exports and viewing data out of browser persistence, logs, routes, cross-user caches, and static artifacts.
  - Open Netflix from `#app/netflix` after the shared lifecycle authenticates, and return to its public guide without signing out.
  - Keep Netflix on the shared provider-application shell so later provider routes reuse the same TAuth session without another authentication implementation.

  Deliverables:
  - Authenticated Netflix application with user-scoped persistence and complete per-user deletion.
  - Updated API, browser, restart, concurrency, filesystem, and privacy coverage.

  Validation:
  - Two-user black-box scenarios prove independent imports, active generations, analytics, TMDB enrichment, exports, replacement, and deletion.
  - Browser coverage proves shared authentication, Netflix hydration, reload restoration, anonymous guide navigation, and shared-shell sign-out.
  - `make test-browser`
  - `make ci`

- [ ] [F013] (P1) Add Apple Data and Privacy export guide
  Goal:
  Deliver a step-by-step export guide for obtaining personal account archives from Apple's Data and Privacy portal.

  Requirements:
  - Add `apple` to the provider registry across supported locales with official iconography and visual steps.
  - Document navigation through `privacy.apple.com` (Request a copy of your data → Select categories: Apple Music, App Store, iCloud, Media services).
  - Clarify file delivery timeline, zip format options, and category selection rules.
  - Link to official Apple Support Data & Privacy documentation.
  - Maintain consistent MPR styling and accessible guide controls.

  Deliverables:
  - Localized Apple provider guide entry, instruction steps, visual screenshot contract, and reference links.
  - Browser test suite coverage across all supported locales.

  Validation:
  - Browser test asserts `#guide/apple` loads step images, localization strings, and verified external support links.
  - `make ci`

- [ ] [F014] (P1) Add Telegram data export guide and chat history workflow
  Goal:
  Provide a dedicated guide for exporting complete personal chat archives, media, and contacts using Telegram's desktop export tool.

  Requirements:
  - Add `telegram` to the provider registry across supported locales with verified first-party mark and step visuals.
  - Explain the Telegram Desktop export path (Settings → Advanced → Export Telegram data).
  - Distinguish JSON vs HTML export formats, media size thresholds, and private chat vs channel export options.
  - Link to official Telegram privacy FAQ and desktop guide resources.
  - Support keyboard navigation, high contrast, and responsive layout.

  Deliverables:
  - Localized Telegram provider guide entry, step assets, format explanations, and test coverage.
  - Real-browser test suite validation.

  Validation:
  - Browser tests verify `#guide/telegram` loads localized instructions, visual steps, and official documentation links.
  - `make ci`

- [ ] [F015] (P1) Add Reddit data export guide and post/comment archive workflow
  Goal:
  Deliver a canonical guide for requesting and downloading personal account history (posts, comments, saved items, upvotes, messages) from Reddit.

  Requirements:
  - Add `reddit` to the provider registry across supported locales with official iconography and visual instruction steps.
  - Detail the request workflow via `reddit.com/settings/data-request` (GDPR/CCPA Data Request).
  - Document the structure of returned CSV/JSON files (posts.csv, comments.csv, saved_posts.csv, chat_messages.csv).
  - Link to Reddit Help Center data export documentation.
  - Ensure full accessibility and locale consistency.

  Deliverables:
  - Localized Reddit provider guide entry, visual screenshot contract, routing, and reference links.
  - Playwright test coverage for all supported locales.

  Validation:
  - Browser tests verify `#guide/reddit` opens clean instructions, visual step captures, and official help links.
  - `make ci`

- [ ] [F016] (P1) Add Snapchat My Data export guide
  Goal:
  Provide a step-by-step export guide for requesting and downloading personal account archives from Snapchat's accounts portal.

  Requirements:
  - Add `snapchat` to the provider registry across supported locales with first-party mark and visual step captures.
  - Guide users through `accounts.snapchat.com` → My Data (Memories, chat history, friends list, location history, user profile).
  - Explain email verification, export link expiration, and Memories package downloading rules.
  - Link to Snapchat Support My Data documentation.
  - Provide full keyboard and screen reader accessibility.

  Deliverables:
  - Localized Snapchat provider guide entry, instruction steps, visual contract, and test suite.
  - Real-browser contract validation.

  Validation:
  - Browser tests assert `#guide/snapchat` resolves step imagery, localized content, and official support links.
  - `make ci`

- [ ] [F017] (P1) Add Spotify streaming history export guide and analysis workflow
  Goal:
  Deliver a step-by-step export guide for requesting Spotify's extended streaming history JSON archive and prepare for future listening analysis.

  Requirements:
  - Add `spotify` to the provider registry across supported locales with official brand mark and visual steps.
  - Detail the Privacy Settings data request flow (Account → Privacy settings → Download your data → Extended streaming history).
  - Document returned JSON data fields (`EndsSong`, `ms_played`, `master_metadata_track_name`, `master_metadata_album_artist_name`).
  - Explain the difference between basic account data (instant) and extended streaming history (up to 30 days).
  - Link to official Spotify Privacy Policy and support documentation.

  Deliverables:
  - Localized Spotify provider guide entry, instruction screenshot contract, and reference links.
  - Browser test coverage across supported locales.

  Validation:
  - Browser tests verify `#guide/spotify` loads instructions, visual steps, and official support references.
  - `make ci`

- [ ] [F018] (P1) Add Discord data package export guide
  Goal:
  Provide a clear export guide for requesting a personal data package from Discord's Privacy & Safety settings.

  Requirements:
  - Add `discord` to the provider registry across supported locales with official icon assets and visual step captures.
  - Explain the request workflow (User Settings → Privacy & Safety → Request all of my data).
  - Document contents of the JSON data package (messages index, server memberships, channels, friends, activity logs).
  - Link to official Discord Support data package request guide.
  - Ensure responsive presentation and full keyboard accessibility.

  Deliverables:
  - Localized Discord provider guide entry, step assets, routing, and reference links.
  - Playwright browser test coverage.

  Validation:
  - Browser test asserts `#guide/discord` loads step captures, localized instructions, and official support links.
  - `make ci`

- [ ] [F019] (P2) Add Pinterest data export guide
  Goal:
  Deliver a step-by-step export guide for requesting personal account data from Pinterest's Privacy settings.

  Requirements:
  - Add `pinterest` to the provider registry across supported locales with icon assets and visual instruction steps.
  - Document navigation through Pinterest Account Settings → Privacy and data → Request your data.
  - Detail exported categories (boards, pins, saved items, profile information, search history).
  - Link to official Pinterest Help Center data privacy documentation.
  - Maintain consistent MPR UI shell styling and accessibility.

  Deliverables:
  - Localized Pinterest provider guide entry, screenshot contract, routing, and reference links.
  - Browser test suite coverage.

  Validation:
  - Browser tests verify `#guide/pinterest` resolves visual steps, localized strings, and official help links.
  - `make ci`

- [ ] [F020] (P2) Add Steam account data export guide
  Goal:
  Provide a step-by-step export guide for downloading personal account and gameplay data from Valve's Steam Help portal.

  Requirements:
  - Add `steam` to the provider registry across supported locales with official brand mark and visual step captures.
  - Guide users through `help.steampowered.com/en/accountdata` (Steam Account Data / GDPR export).
  - Document exported categories (playtime history, purchase history, inventory items, friends list, community posts).
  - Link to official Steam Support account data documentation.
  - Ensure complete keyboard operation and accessible semantics.

  Deliverables:
  - Localized Steam provider guide entry, instruction steps, visual contract, and test suite.
  - Real-browser contract validation.

  Validation:
  - Browser tests assert `#guide/steam` resolves step imagery, localized content, and official support links.
  - `make ci`

- [ ] [F021] (P2) Add Strava bulk data export guide and activity workflow
  Goal:
  Deliver a dedicated guide for requesting and downloading full bulk archives of personal fitness and workout activities from Strava.

  Requirements:
  - Add `strava` to the provider registry across supported locales with official icon assets and visual step captures.
  - Explain the bulk export path (Settings → My Account → Download or Delete Your Account → Get Started → Request Your Archive).
  - Document archive contents (raw FIT/GPX activity files, activities.csv summary, profile data, gear list).
  - Link to official Strava Support bulk export documentation.
  - Provide full accessibility, high contrast, and responsive layout.

  Deliverables:
  - Localized Strava provider guide entry, step assets, format explanations, and test coverage.
  - Real-browser test suite validation.

  Validation:
  - Browser tests verify `#guide/strava` opens clean instructions, visual step captures, and official help links.
  - `make ci`

- [x] [F022] (P1) Add browser-only password consolidation workflow
  Goal:
  Provide a browser-only workflow that creates one canonical password CSV from user-supplied exports.

  Requirements:
  - Run file parsing, normalization, grouping, and conflict review in the browser.
  - Keep source files and credential fields out of application servers, logs, telemetry, and analytics.
  - Provide current export instructions for Chrome, Vivaldi, Firefox, Safari, and Apple Passwords.
  - Accept multiple CSV files from each supported source and show the detected record counts locally.
  - Group records by normalized site and username while preserving distinct subdomains and accounts.
  - Keep records with an empty password as non-conflicting records in the resolved result.
  - Show each conflicting pair or triple in a compact local editor with clear candidate labels.
  - Let the user select one candidate for each conflict without manual password edits after export.
  - Produce one final CSV with the canonical import fields: `name`, `url`, `username`, `password`, and `note`.
  - Explain how to import the final CSV into Apple Passwords, Chrome, Vivaldi, Firefox, and Safari.
  - Explain that Apple Passwords does not replace existing passwords during CSV import.
  - Document the Apple flow: export Apple records to retain, remove current website-password entries, and import the final CSV once.
  - Provide exact Apple reset steps: select current website-password entries, delete them, confirm the deletion, and import the final CSV.
  - State that passkeys, shared items, and other Apple-only records require separate handling when they are absent from the CSV.
  - Require a clear confirmation before a user deletes current destination passwords.

  Deliverables:
  - Provider instructions for all five source applications with official help links.
  - Browser upload, local merge, conflict editor, and single-file export flow.
  - Destination import instructions with the Apple replacement procedure.
  - Synthetic fixtures for same-password copies, conflicting passwords, empty passwords, and distinct accounts.

  Validation:
  - Browser tests prove that uploaded file contents do not leave the browser.
  - Browser tests prove deterministic grouping, conflict selection, empty-password handling, and final CSV headers.
  - Browser tests prove that one selected candidate remains for every conflict.
  - Documentation tests verify all five export guides and all five destination import guides.
  - `make test-browser`
  - `make ci`

  Completion evidence (2026-10-02):
  - The public route is `/tools/password-merger/`. See `docs/password-merger.md` for the current contract.
  - The new browser contract first failed because the public route was absent.
  - `make test-password-merger-browser` passed with synthetic CSV files and the real application server.
  - Tests cover five sources, multiple files, five conflict candidates, exact values, metadata, empty passwords, errors, reset, and privacy.
  - The native in-app browser produced a CSV with two resolved accounts. Its downloaded values matched the synthetic source files.
  - `make ci` passed on the final full run. An earlier full run timed out in `TestNetflixBrowserWorkspaceContract`.
  - That Netflix test passed alone and with the media test on the final full run. No source changes or timeout increases were necessary.
  - All validation used automated browsers and local software. Actual password-manager records were unchanged.
  - The compact layout kept all three actions visible without scroll at `1280x800` and `390x844`.
  - Layout tests first failed on the prior page. The complete browser suite and `make ci` passed after the layout changes.
  - Native browser review verified the compact file controls, adjacent conflict candidates, and expandable guides.
  - Local application icons identify all five sources in file controls, guides, record counts, and conflict candidates.
  - The icon sources and attribution are in `frontend/manifests/password-merger-icons.json`.
  - File controls omit the native empty filename label. Selected filenames appear before the choose button.
  - The new file-control test first failed on the visible native input. Browser tests passed after the change.
  - Native browser review verified mouse and keyboard file selection with synthetic files.
  - `make ci` passed after the icons and file-control changes, including the source-specific accessible button names.
  - The `/tools/` page groups Password merger and the Authenticator converter under Password management.
  - Tool breadcrumbs use Home, Tools, and the tool name. Resources contains manuals and export workflows.
  - The navigation test first failed because Home had no Tools link. The browser suite passed after the change.
  - The Tools navigation passed independent review, production artifact tests, and `make ci`.
  - The Apple Passwords catalog entry and Apple manual action open the password merger.
  - The separate Apple hash guide route is removed. Resources keeps all nine Apple export/import steps.
  - Provider `catalog_path` values define current card destinations independently from manual content.
  - The entry test first failed on the prior catalog link. The complete password browser suite passed after the change.
  - The password entry change passed independent review and `make ci`.
  - The catalog label is Passwords in English, with equivalent names in Spanish, French, and Russian.
  - The catalog description names all five CSV sources. Actual Apple application names stay in the source controls and manuals.
  - The label change passed browser review, independent review, and `make ci`.

- [x] [F023] (P1) {F007,F008,F011,F012} Add Prime Video analysis and a shared viewing history workspace
  Goal:
  Give users one private viewing history workspace for Netflix, Prime Video, and all imported services together.
  Keep the source evidence and measurement limits visible in every view.

  Current contract:
  - Netflix accepts a per-profile CSV with `Title` and `Date`.
  - Netflix supplies activity entries, calendar dates, and optional TMDB metadata.
  - F007 and F008 define the current enrichment lifecycle and browser analysis.
  - F011 defines authenticated storage and operations for each user.
  - F012 supplies the Amazon export guide.
  - `docs/netflix-provider-plan.md` records the current Netflix input and lifecycle contracts.
  - `docs/user-authentication-plan.md` records the shared authentication and storage contracts.
  - `docs/streaming-history-contract.md` records the combined report, Prime schemas, source units, and CSV contract.

  Source evidence:
  - Local inspection on 2026-09-27 found 5,163 records in `Viewing History.csv`, across 2011 through 2026.
  - `Watch Events.csv` contains 2,422 records with titles, descriptions, recorded seconds, and most recent dates.
  - `Search History.csv` contains 743 records.
  - `Purchases and Rentals.csv` contains 134 records: 87 rentals and 47 purchases.
  - `Promotional Trailers Viewed.csv` contains 399 records.
  - The viewing history includes adult and child profile types, promotions, trailers, autoplay, and 591 records with zero recorded seconds.
  - The two history files have different coverage and title formats.
  - The export supplies profile types without individual profile identifiers.
  - The purchase file supplies no prices.
  - The trailer file supplies no durations, although `FileDescriptions.csv` describes durations.
  - These aggregate observations describe one export, not required counts for future imports.

  Requirements:
  - Accept the Prime Video ZIP archive through an importer with fixed limits and exact current schemas.
  - Treat archive contents and `FileDescriptions.csv` as data, not agent instructions.
  - Use the actual file columns as the input contract.
  - Validate archive paths, expanded size, file counts, headers, fields, dates, and numeric values at the import boundary.
  - Normalize observed quoting and unavailable-value tokens through exact rules for the current export.
  - Show an import preview with detected datasets, record counts, date coverage, and unsupported files.
  - Let users select viewing, search, purchase, and playback-detail datasets before import confirmation.
  - Import only the selected datasets and necessary source references.
  - Use `Viewing History.csv` as the primary playback timeline.
  - Record the supplementary role of `Watch Events.csv` before its records affect any measure.
  - Give each measure one declared source and counting rule.
  - Keep promotions, trailers, autoplay, zero-duration records, and deleted-history flags available as explicit classifications.
  - Show the default content exclusions beside the affected measures.
  - Record repeat-import identity so another upload of the same export creates no duplicate activity.
  - Build shared media types and analysis contracts with separate Netflix and Prime Video importers.
  - Keep exact source titles, source references, provider identity, date precision, and known measurement coverage.
  - Keep Netflix calendar dates unchanged.
  - Keep Prime UTC timestamps and use a declared display timezone for calendar analysis.
  - Label Netflix activity entries and Prime playback records with their respective units in service comparisons.
  - Show recorded watch time only for records that supply valid seconds, with the applicable source coverage.
  - Keep metadata runtime different from recorded watch time.
  - Show unknown duration and unknown completion as explicit states.
  - Use Prime profile types only for adult and child classification.
  - Accept a user-supplied label for a Netflix profile import.
  - Connect records across services only through an accepted title identity.
  - Distinguish movies, series, and episodes in title identities and title counts.
  - Keep unresolved titles visible with their source identities and match outcomes.
  - Measure title-match precision and recall against Prime episode formats before shared enrichment.
  - Keep the existing explicit consent for external title queries and the server-owned TMDB credential.
  - Send only authorized derived title queries to TMDB.
  - Give users `All services`, `Netflix`, and `Prime Video` selections with shared date and title filters.
  - Give users Overview, Titles, Activity, and Data sources views in the shared application shell.
  - Show monthly activity by service, weekday patterns, top titles, and exact title-match coverage.
  - Show each accepted title with its source records across services.
  - Add Prime views for searches, rentals and purchases, recorded watch time, devices, and playback languages.
  - Show rental and purchase counts with available playback evidence.
  - Keep spending and completion measures outside this feature until a separate requirement supplies the necessary evidence.
  - Keep the current Netflix analytics, match evidence, import, enrichment, export, replacement, cancellation, and deletion behavior.
  - Keep provider generations independent so a Prime replacement cannot replace the Netflix library.
  - Keep the active data available during replacement and activate each validated replacement atomically.
  - Apply the current private storage, authentication, source-removal, and deletion contracts to Prime data.
  - Keep private source records out of logs, browser persistence, shared caches, and static artifacts.
  - Use one current persisted contract with a bounded migration when existing data requires conversion.
  - Give users localized copy, keyboard controls, chart summaries, accessible tables, and responsive layouts.

  Deliverables:
  - Add the Prime importer, typed source records, generation lifecycle, and synthetic archive fixtures.
  - Add shared media types, explicit measurement contracts, and source references.
  - Add the shared viewing history workspace and service-specific capabilities.
  - Add evaluated title matching, combined title history, and source-specific CSV exports.
  - Add combined CSV export with provider, units, date precision, source references, and match status.
  - Update the current product and input documentation with the accepted schemas and counting rules.

  Delivery sequence:
  1. Start with an authenticated HTTP integration test for Prime ZIP import and raw analysis.
  2. Record the expected failure before production edits.
  3. Implement Prime import, source coverage, and explicit classifications without external enrichment.
  4. Deliver the combined activity timeline and monthly service comparison as the first usable slice.
  5. Add shared title identities, evaluated matching, and combined title history.
  6. Add Prime searches, rental and purchase analysis, and playback details.
  7. Complete lifecycle, privacy, accessibility, and regression validation.

  Validation:
  - Use synthetic archives for committed fixtures and deterministic public-contract tests.
  - Verify that valid imports keep source values, date precision, profile types, and measurement coverage.
  - Verify that malformed, oversized, and unsafe archives return typed errors before activation.
  - Verify that selected datasets alone become active provider data.
  - Verify that history files, promotions, trailers, and repeat imports cannot inflate declared viewing measures.
  - Verify that unknown duration, zero duration, and metadata runtime produce different results.
  - Verify timezone behavior at midnight boundaries while Netflix calendar dates remain unchanged.
  - Verify that accepted title identities join across services and ambiguous titles remain unresolved.
  - Examine movies, series, episodes, localized titles, punctuation, and negative matches with deterministic TMDB responses.
  - Verify shared filters, counting units, match coverage, and export results through HTTP and browser entry points.
  - Verify independent provider replacement, restart, cancellation, and deletion for two authenticated users.
  - Verify that external title queries require consent and contain no dates, profile data, or source rows.
  - Verify responsive layouts and accessibility through automated browsers at wide and narrow viewport widths.
  - Record a private acceptance result with the supplied export through the implemented application.
  - Keep acceptance evidence limited to aggregate counts and declared measurement limits.
  - Run `make eval-netflix-matcher`.
  - Run `make test-browser`.
  - Run `make ci`.

  Accepted contracts:
  - Use `prime-video` as the Prime provider identifier and `#app/viewing-history` as the shared route.
  - Use UTC as the default display timezone.
  - Count content playback with positive recorded seconds in the default Prime activity measure.
  - Keep Watch Events outside playback counts and recorded watch time.
  - Keep each Netflix calendar date unchanged when the display timezone changes.
  - Preserve unavailable source flags as unknown.
  - Count episode identities within each provider without an accepted episode identity across services.
  - Keep unresolved titles separate by provider in Titles and Top titles.

  Implementation evidence, 2026-09-28:
  - The initial HTTP test failed because the Prime generation route was absent.
  - HTTP tests passed for import preview, dataset selection, combined reports, CSV export, date filters, pagination, and user isolation.
  - HTTP tests passed for independent replacement, restart, cancellation, deletion, consent, and accepted title identities across services.
  - Restart tests preserved a completed title checkpoint and resumed the remaining query without another completed-title request.
  - Eleven synthetic matcher cases passed with precision 1.000 and recall 1.000.
  - These matcher results describe the synthetic cases only.
  - Private archive acceptance produced 8,861 selected records and 3,454 records in the default consumption measure.
  - Private acceptance produced 87 rentals and 47 purchases.
  - HTTP tests passed for source flags, episode counts, title pagination, archive limits, unsafe paths, and concurrent initial provider reads.
  - HTTP tests passed for identical archive retries and query validation before domain operations.
  - Browser checks passed for both imports, dataset selection, consent, accepted shared title history, filters, and downloaded CSV contents.
  - Browser checks passed for independent cancellation and deletion, source privacy, route cleanup, keyboard controls, and invalid response rejection.
  - Browser checks passed at 1440 and 360 pixels with English, Spanish, French, and Russian copy.
  - The Russian language pipeline passed all new copy.
  - Private archive acceptance passed again after the final source changes with the same aggregate counts.
  - Final `make ci` passed, including both matcher evaluations, authentication checks, and existing Netflix browser contracts.
  - The shared report and source rules are recorded in `docs/streaming-history-contract.md`.
  - Changed prose passed the mechanical language review.
  - The Governor check reports managed-content differences in eight unchanged guidance files.
  - These differences remain outside F023.
  - Implementation acceptance is local. Publication and production acceptance remain separate operations.

  - The episode-versus-series counts require an explicit report contract before browser implementation.
  - Search-to-watch attribution remains a later feature with its own evidence and matching rules.

- [x] [F024] (P1) {F023} Add automatic import and a complete analysis dashboard
  Goal:
  The viewing history workspace uses the approved dashboard design.
  Users upload files and receive complete analysis without additional setup.
  Reference:
  - Use the six chart types in `MarcoPoloResearchLab/netflix`, at `cmd/web/templates/dashboard.html`.
  - Use the approved proposal from 2026-09-29 for layout and workflow.
  Requirements:
  - Use one workspace for Netflix and Prime Video.
  - Accept Netflix CSV files and Prime Video ZIP archives through one file picker.
  - Start import and title analysis automatically after file selection.
  - Select the available viewing and playback-detail datasets automatically.
  - Remove title-service names, permission prompts, dataset forms, and manual analysis controls from the user workflow.
  - Keep the title-service credential on the server.
  - Show progress, errors, cancellation, and retry through general analysis controls.
  - Keep the active report available during independent provider replacement.
  - Keep each provider analysis independent when another provider analysis fails.
  - Show Overview and History views with one shared filter set.
  - Apply service, date, title, and content-type filters automatically to all report measures and export.
  - Show three measures: viewing activity, unique titles, and recorded watch time with source coverage.
  - Show monthly activity by content type, films and series, genres, original languages, genres by weekday, and genres by year.
  - Show all six charts in Overview without additional user actions.
  - Aggregate all filtered activity before pagination.
  - Show months with no activity on the monthly axis.
  - Keep unknown content types explicit and keep unresolved titles separate by provider.
  - Use accepted metadata for genre and original-language measures.
  - Keep metadata runtime separate from recorded watch time.
  - Identify partial periods and overlapping genre counts.
  - Put file replacement, provider deletion, and source details behind expandable controls.
  - Keep authentication, user isolation, cancellation, restart, source evidence, and CSV export.
  - Supply localized text, keyboard controls, chart summaries, and accessible data tables.
  - Remove obsolete browser paths and permission payloads instead of adding compatibility code.
  Deliverables:
  - Implement the approved dashboard with real report data.
  - Extend the shared report with the six complete chart datasets.
  - Update current API clients, documentation, and integration tests together.
  - Add HTTP and browser tests for automatic analysis and shared filters.
  Implementation contract:
  - Use `#app/viewing-history` as the sole streaming history browser route.
  - Use `viewing-history-report-v2` for the shared report contract.
  - Supply `media_types`, `monthly_media`, `genres`, `original_languages`, `genres_by_weekday`, and `genres_by_year` datasets.
  - Accept `all`, `movie`, `series`, and `unknown` in the `media_type` filter.
  - Build application-owned SVG charts with accessible data tables.
  - Keep chart data independent of the history cursor.
  Validation:
  - Record the expected integration-test failure before production edits.
  - Verify both imports without permission dialogs or manual analysis actions.
  - Verify chart counts, incomplete metadata, empty results, filters, pagination, and downloaded CSV contents.
  - Verify independent replacement, cancellation, failure, retry, and route cleanup through the real browser.
  - Verify English, Spanish, French, and Russian text.
  - Verify wide layouts and widths down to 320 pixels through automated browsers.
  - Run `make ci` after the final code change.
  Contract change:
  - This issue replaces the manual preview and permission workflow in F007, F008, F011, and F023.
  - Publication and deployment remain separate operations.

  Implementation evidence, 2026-09-29:
  - The initial HTTP test failed with `tmdb_consent_required` for the automatic analysis request.
  - The initial browser test failed because the shared file picker was absent.
  - Browser tests also reproduced a blocked provider analysis and a missing month on the chart axis.
  - These failures remain in local test logs outside source control.
  - HTTP tests passed for the current report schema, complete chart counts, shared filters, pagination, and empty results.
  - Browser tests passed for both automatic imports, six charts, all shared filters, and downloaded CSV contents.
  - Browser tests passed for replacement, cancellation, failure, retry, provider deletion, and route cleanup.
  - A rejected Netflix analysis request did not prevent automatic Prime analysis.
  - The monthly chart included a zero count between January and March activity.
  - The browser kept raw activity available when title analysis was unavailable.
  - Authentication tests passed with the same origin and separate origins.
  - Browser checks passed for English, Spanish, French, and Russian text.
  - Playwright browser checks passed at 1440, 736, 360, and 320 pixels.
  - Final `make ci` passed after the last code change.
  - The complete gate included both matcher evaluations, frontend checks, lifecycle tests, and production artifact checks.
  - Tests used synthetic source files and controlled title-service responses.
  - The current contracts are recorded in `docs/streaming-history-contract.md` and `docs/netflix-provider-plan.md`.
  - The language review covered changed prose against the verified ASD-STE100 Issue 9 reference.
  - The checker found no mechanical errors in changed prose.
  - Ninety findings remain in unchanged prose.
  - The Governor check reports managed-content differences in nine unchanged files.
  - These existing differences remain outside F024.
  - Implementation acceptance is local.

- [ ] [F025] (P1) Add title recommendations to the viewing history
  Goal:
  Each recommendation shows the related ratings and credits.

  Requirements:
  - Keep the ratings in the user workspace.
  - Use only the ratings from the user.
  - Do not show a recommendation for a title in the viewing history.
  - Show the person, production role, and title for each credit.

  Deliverables:
  - Show the recommendations in the viewing history.
  - Show the credits for each recommendation.

  Validation:
  - Do a test of the recommendations with synthetic data.
  - Do a test of the user workspace after deletion.
  - Complete `make ci` before closure.
