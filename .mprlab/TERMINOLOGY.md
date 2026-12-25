# Repository Terminology

This file contains the approved technical nouns and technical verbs for repository documentation.

Use this file with `.mprlab/AGENTS.DOCS.md`. Apply the ASD-STE100 dictionary only within explicitly selected formal STE scope.

Keep this glossary focused on technical terms. For formal STE scope, use the ASD-STE100 dictionary for general words.

Give each term one meaning. Use the same term for the same concept in all documents.

## MPR Lab Technical Nouns

- `emulator`: Software that reproduces a device runtime for application tests.
- `physical device`: Hardware used to run an application or do a device test.
- `simulator`: Software that models a device environment for application tests.

- `acceptance criteria`: Conditions that show that a change has the necessary behavior.
- `active issue tracker`: The canonical file that contains current work.
- `ADR`: An architecture decision record.
- `adapter`: A code unit that connects a core module to an external system.
- `agent guide`: A file that gives binding instructions to an agent.
- `API`: A repository-owned application programming interface.
- `API contract`: The canonical schema and behavior of an API.
- `ASD-STE100`: The Simplified Technical English standard for technical documentation.
- `architecture`: The structure, boundaries, and ownership of a software system.
- `App Store Connect`: The Apple service that receives and manages iOS store artifacts.
- `artifact`: A file or image that a build, release, or generator creates.
- `backlog`: The set of unresolved issues in the active issue tracker.
- `backend client`: A code unit that sends requests to a backend.
- `browser frontend`: A user interface that operates in a web browser.
- `build`: A process or output that converts source code into an artifact.
- `changelog`: A file that records completed changes for releases.
- `CI`: The repository continuous-integration system.
- `CLI`: A command-line interface.
- `code path`: A sequence of operations in source code.
- `config`: Source-controlled configuration data.
- `container`: An isolated runtime package with an application and its dependencies.
- `contract`: A binding definition of behavior, data, or ownership.
- `documentation`: Technical information in repository documents.
- `coverage`: Evidence that tests exercise specified behavior.
- `dependency`: An external or internal component that a system requires.
- `deployment`: An operation that changes a runtime environment.
- `domain type`: A type that represents validated domain data.
- `EAS`: Expo Application Services for hosted build, submission, and update operations.
- `endpoint`: One HTTP API address and its operation.
- `end user`: The person who requests or receives the agent work.
- `Expo`: A framework and source config system for React Native mobile clients.
- `Expo CLI`: The Expo command-line tool for local development and native project generation.
- `Google Play`: The Google service that receives and manages Android store artifacts.
- `issue`: One tracked unit of work.
- `issue tracker`: A file or system that contains issues.
- `language checker`: A tool that finds specified language errors.
- `language review`: An agent-owned examination of text against language rules and terminology.
- `manifest`: A source-controlled file that declares resources or configuration.
- `mobile client`: An application for a mobile platform.
- `mobile store artifact`: A signed `.ipa` or `.aab` file for store publication.
- `native toolchain`: The platform tools that build and sign a mobile store artifact.
- `payload`: Structured data that crosses a system boundary.
- `PDF`: A file that uses the Portable Document Format.
- `PRD`: A product requirement document.
- `producing agent`: The agent that creates or changes technical prose.
- `pull request`: A proposed Git change for review and merge.
- `repository`: A source-controlled project and its files.
- `reference cache`: A private local directory that stores a verified official reference.
- `route`: An API or user-interface address and its handler.
- `runbook`: A technical procedure for an operator or agent.
- `runtime`: An operating instance of a service or application.
- `schema`: A machine-readable definition of structured data.
- `SHA-256`: A cryptographic digest that identifies the verified official reference.
- `source code`: Human-readable instructions that define software behavior.
- `source blocker`: A failure that prevents access to a necessary official source.
- `stack guide`: An agent guide for one language, framework, or runtime.
- `STE reference`: The verified official ASD-STE100 PDF that controls a language review.
- `store publisher`: A repository-owned tool that submits a mobile store artifact directly to its store.
- `technical document`: A repository document that contains technical information or instructions.
- `technical noun`: A subject-field noun that the repository approves.
- `technical prose`: English technical text outside code and source-controlled literals.
- `technical verb`: A subject-field verb that the repository approves.
- `validation`: Evidence that a change obeys its current contract.
- `worktree`: A Git checkout that has its own working directory.

- `characterization test`: A test that records current observable behavior before a refactor.
- `file permission mode`: A number or symbol that gives filesystem access bits.
- `GitHub Pages`: The GitHub service that hosts a static website from a repository branch.
- `integration test`: A test of a contract between real components through the relevant entry point, with other dependencies controlled when necessary.
- `production code`: Source code that implements repository behavior outside the test suite.
- `public entry point`: An interface through which a user or caller uses repository behavior.
- `static website`: A browser frontend that uses generated files without a website server runtime.
- `test-driven development`: A coding sequence that uses tests of expected behavior to guide implementation.
- `unit test`: An in-process test of a unit's observable behavior with controlled dependencies.
- `website hostname`: The hostname that identifies a public static website.

- `dependency injection`: A design that supplies a component's dependencies from outside that component.

- `end-to-end test`: A test of a complete user or caller workflow through the application entry point.
- `test double`: A substitute for a dependency during a test.
- `test pyramid`: A strategy with many fast unit tests, fewer integration tests, and a small number of end-to-end tests.
- `test shim`: A test-scoped patch or wrapper that redirects a dependency call.
- `modal editor`: A modal that creates or changes application data.
- `interface style`: The visual and navigation approach of an application or screen: `native` or `artistic`.
- `navigation chrome`: The bars, toolbars, and controls that surround screen content and let the user move between screens.
- `MPR Lab governance block`: The root `AGENTS.md` text between the `<!-- BEGIN MPRLAB-GOVERNANCE -->` and `<!-- END MPRLAB-GOVERNANCE -->` markers. The normalizer replaces this text.

## Repository Technical Nouns

- `password CSV`: A CSV file that contains exported or selected account passwords.
- `password conflict`: Different nonempty passwords for the same website origin and username.
- `password candidate`: One distinct password value and its source records in an account group.
- `plaintext`: Data that a reader can use without decryption.
- `setup URI`: A URI that contains verification code configuration data.
- `website origin`: The scheme, host, and port of a website URL.

- `dashboard`: The browser view that presents related analysis charts and measures.
- `content type`: The movie, series, or unknown classification used in shared report filters.
- `original language`: The original language of a title supplied by accepted metadata.
- `file picker`: The browser control that selects source files for import.
- `source coverage`: The records, dates, and measures that the imported files supply.
- `chart`: A visual representation of report measures.
- `chart tooltip`: The chart text that shows the label and count at a pointer position.
- `analysis`: The operations that classify titles and calculate report measures.

Add repository-specific technical nouns below this line.

- `provider map`: The explicit Google, Apple, and password entries in shared authentication configuration.
- `migration`: A bounded change from an obsolete contract to the current contract.
- `viewing history`: The workspace that presents imported screen-media activity from supported services.
- `activity entry`: One title and calendar date supplied by the Netflix export.
- `playback record`: One record of playback supplied by the Prime Video export.
- `recorded watch time`: The seconds of playback supplied by a service, with known source coverage.
- `date precision`: Whether a source supplies a calendar date or an exact timestamp.
- `profile type`: The adult or child classification supplied by Prime Video.
- `source reference`: The provider, file, and row that supplied an imported value.
- `title identity`: The versioned identity of a movie, series, or episode used for title grouping.
- `title match`: The accepted, review, or unmatched result of a title lookup.
- `rating`: The user's opinion of a title or season.
- `production role`: The job of a person who makes a movie or series.
- `credit`: The name and production role of a person for a title.
- `recommendation`: A title that the application shows to a user on the basis of ratings and credits.
- `metadata`: Descriptive title data supplied by an accepted external title match.
- `TMDB`: The external title service used for automatic metadata enrichment.
- `IMDb title ID`: The identifier that IMDb assigns to a movie or series, supplied here through TMDB external IDs.
- `checkpoint`: A persisted result that lets an interrupted generation continue after restart.
- `enrichment`: The operation that adds accepted external title metadata to imported activity.
- `generation`: One immutable provider dataset with its lifecycle state and source identity.
- `import preview`: The list of detected datasets and counts shown before import confirmation.
- `dataset`: A collection of source records selected for import and analysis.
- `capability`: A declared operation or measure that a provider can supply.
- `ZIP archive`: The compressed file container accepted at the Prime Video import boundary.
- `CSV`: The tabular text format used by the current Netflix and Prime Video exports.
- `source classification`: The series evidence, or absence of type evidence, supplied by an imported title.
- `title interpretation`: One division of a source title into query, series, and episode fields.
- `cursor`: A report position that identifies its collection, active source revision, and filters.
- `form draft`: Browser memory that contains input values before the user submits an action.
- `title candidate`: One TMDB search result before title match acceptance.
- `provider state`: The active generation, pending generation, and capabilities of one provider.
- `revision conflict`: A report request whose cursor identifies a previous source revision.

```text
- `term`: Definition with one meaning.
```

## MPR Lab Technical Verbs

- `archive`: Move completed history from the active issue tracker to durable storage.
- `authenticate`: Confirm the identity of a client or user.
- `authorize`: Confirm that an identity can do an operation on a resource.
- `build`: Convert source code into an executable or generated artifact.
- `cache`: Store a verified reference outside a target repository for repeated use.
- `commit`: Record a Git change in repository history.
- `configure`: Set source-controlled values that control system behavior.
- `deploy`: Change a runtime environment to use a specified artifact and configuration.
- `file`: Add an issue to the active issue tracker.
- `generate`: Create an artifact from its canonical source.
- `lint`: Use static rules to find source or document errors.
- `merge`: Add the changes from a pull request to its target branch.
- `normalize`: Change a file to obey one canonical format or contract.
- `parse`: Convert input data into a typed internal value.
- `publish`: Make an artifact available outside the source repository.
- `refactor`: Change code structure without a change to public behavior.
- `regenerate`: Create a generated artifact again from its canonical source.
- `redistribute`: Provide a third-party reference outside its approved distribution method.
- `render`: Convert source data into a visible or machine-readable output.
- `retrieve`: Get an official reference from its approved source.
- `review`: Examine an artifact against its requirements and record the result.
- `scan`: Use an automated process to find specified source patterns.
- `serialize`: Convert a typed value into a transport or storage representation.
- `validate`: Confirm that an input or artifact obeys its contract.
- `verify`: Confirm a result at its public or runtime boundary.

Use the simple present, simple past, simple future, imperative, or infinitive form of these verbs.

## Repository Technical Verbs

- `aggregate`: Calculate complete report measures from the filtered source records.

Add repository-specific technical verbs below this line.

```text
- `term`: Definition with one meaning and the approved verb forms.
```
