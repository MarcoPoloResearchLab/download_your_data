// @ts-check

import {
  cancelGeneration,
  cancelPrimeGeneration,
  confirmPrimeSelection,
  createLocalGeneration,
  createPrimeGeneration,
  createTMDBGeneration,
  deleteNetflixProvider,
  deletePrimeProvider,
  deleteHistoryProvider,
  exportMediaCSV,
  getMediaReport,
  getNetflixProvider,
  getImportReviews,
  getImportMappingSuggestions,
  cancelImportReview,
  getPrimeProvider,
  getHistoryProvider,
  uploadHistorySnapshot,
  uploadPrimeArchive,
  uploadViewingActivity,
  setImportColumnMapping
} from './api.js';
import {element} from './dom.js';
import {RecommendationView} from './recommendations.js';
import {MEDIA_COPY} from './media-copy.js';
import {dashboardCharts, observeDashboardCharts} from './media-charts.js';
import {catalogHash, mediaImportHash, VIEWING_HISTORY_ROUTE} from './routing.js';

/** @type {import('./api.js').MediaReport|null} */
let report = null;
/** @typedef {import('./api.js').MediaReport} MediaReport */
/** @typedef {import('./api.js').MediaTitle} MediaTitle */
/** @typedef {import('./api.js').MediaActivity} MediaActivity */
/** @typedef {import('./routing.js').MediaImportProvider} MediaImportProvider */
/** @typedef {{records: MediaActivity[], next: string, failed: boolean, request: AbortController|null, render: () => void}} HistoryEntries */
/** @type {Map<string, HistoryEntries>} */
const expandedTitles = new Map();
/** @type {import('./api.js').PrimeSnapshot|null} */
let prime = null;
/** @type {Record<import('./api.js').SnapshotProvider, import('./api.js').HistorySnapshot|null>} */
const importedSources = {crunchyroll: null, youtube: null};
let netflix = null;
let filter = newFilter();
let view = 'overview',
  busy = false,
  error = '',
  enabled = false,
  manageOpen = false,
  moreOpen = false,
  aboutOpen = false;
let pollTimer = 0,
  filterTimer = 0;
/** @type {AbortController|null} */
let controller = null;
/** @type {AbortController|null} */
let uploadTransfer = null;
let redraw = () => {},
  disposeCharts = () => {};
let locale = 'en';
/** @type {MediaImportProvider|undefined} */
let importSource;
let localImportID = '';
/** @typedef {{kind:'idle'}|{kind:'suggesting',datasetID:string}|{kind:'confirming'}|{kind:'cancelling'}} MappingOperation */
/** @typedef {{review:import('./api.js').ImportReview,datasets:Record<string,import('./api.js').ImportMapping>,confirmedFieldNames:Set<string>,operation:MappingOperation,error:{key:'mappingSuggestionFailed'|'mappingImportFailed'|'mappingCancelFailed',datasetID?:string}|null}} MappingDraft */
/** @type {Map<string,MappingDraft>} */
const mappingDrafts = new Map();
/** @type {Map<string,AbortController>} */
const mappingRequests = new Map();
let mappingSuggestions = false;
let titlesCursor = '';
/** @type {string[]} */
let titleCursors = [];
const attempted = new Set();
const suspended = new Set();
const resumed = new Set();
const objectURLs = new Set();
const dialogs = new Set();
const LOCALE_TO_TITLE_LANGUAGE = {
  en: 'en-US',
  es: 'es-ES',
  fr: 'fr-FR',
  ru: 'ru-RU'
};
const VIEWS = ['overview', 'history', 'recommendations'];
let discovery = new RecommendationView();
const MEDIA_FILE_INPUT = 'media-files';
const PROVIDER_NAMES = Object.freeze({
  netflix: 'Netflix',
  'prime-video': 'Prime Video',
  crunchyroll: 'Crunchyroll',
  youtube: 'YouTube'
});
/** @type {readonly import('./api.js').SnapshotProvider[]} */
const SNAPSHOT_PROVIDERS = ['crunchyroll', 'youtube'];
const CSV_INPUT = '.csv,text/csv';
const ZIP_INPUT = '.zip,application/zip';
const DASHBOARD_HASH = `#app/${VIEWING_HISTORY_ROUTE}`;
export const CRUNCHYROLL_HEADER = Object.freeze([
  'history_date', 'series_or_collection', 'title',
  'crunchyroll_status', 'format', 'crunchyroll_url'
]);
function newFilter() {
  return {
    provider: 'all',
    timezone: 'UTC',
    title: '',
    start_date: '',
    end_date: '',
    kind: 'all',
    match_status: 'all',
    media_type: 'all'
  };
}
function resetPagination() {
  titlesCursor = '';
  titleCursors = [];
  clearExpandedTitles();
}
function clearExpandedTitles() {
  for (const entries of expandedTitles.values()) entries.request?.abort();
  expandedTitles.clear();
}
function providerName(provider) {
  return PROVIDER_NAMES[provider];
}
function includesProvider(provider) {
  return filter.provider === 'all' || filter.provider === provider;
}
function inScope(provider) {
  return !importSource || importSource === provider;
}
function updateProviders([nextPrime, nextNetflix, nextCrunchyroll, nextYouTube, reviewList]) {
  const revisions = [
    ['prime-video', prime?.active_generation?.id, nextPrime?.active_generation?.id],
    ['netflix', netflix?.active_generation?.id, nextNetflix?.active_generation?.id],
    ['crunchyroll', importedSources.crunchyroll?.revision, nextCrunchyroll?.revision],
    ['youtube', importedSources.youtube?.revision, nextYouTube?.revision]
  ];
  if (revisions.some(([provider, previous, next]) =>
    includesProvider(provider) && previous !== next
  ))
    resetPagination();
  [prime, netflix] = [nextPrime, nextNetflix];
  importedSources.crunchyroll = nextCrunchyroll;
  importedSources.youtube = nextYouTube;
  mappingSuggestions = reviewList.mapping_suggestions;
  const currentKeys = new Set();
  for (const review of reviewList.reviews) {
    const key = reviewKey(review);
    currentKeys.add(key);
    const existing = mappingDrafts.get(key);
    if (existing) existing.review = review;
    else mappingDrafts.set(key, {
      review,
      datasets: Object.fromEntries(review.datasets.map(dataset => [dataset.id, {...dataset.defaults}])),
      confirmedFieldNames: new Set(),
      operation: {kind: 'idle'}, error: null
    });
  }
  for (const key of mappingDrafts.keys()) {
    if (currentKeys.has(key)) continue;
    mappingRequests.get(key)?.abort();
    mappingRequests.delete(key);
    mappingDrafts.delete(key);
  }
}
/** @param {import('./api.js').SnapshotProvider} provider */
async function loadHistoryProvider(provider, signal) {
  if (!inScope(provider)) return null;
  try {
    return await getHistoryProvider(provider, signal);
  } catch (failure) {
    if (signal.aborted || failure.name === 'AbortError') throw failure;
    return null;
  }
}
function loadProviders(signal) {
  return Promise.all([
    inScope('prime-video') ? getPrimeProvider(signal) : null,
    inScope('netflix') ? getNetflixProvider(signal) : null,
    loadHistoryProvider('crunchyroll', signal),
    loadHistoryProvider('youtube', signal),
    getImportReviews(importSource, signal)
  ]);
}
async function reloadAnalysisProviders(signal) {
  const providers = await Promise.all([
    inScope('prime-video') ? getPrimeProvider(signal) : null,
    inScope('netflix') ? getNetflixProvider(signal) : null,
    importedSources.crunchyroll,
    importedSources.youtube,
    getImportReviews(importSource, signal)
  ]);
  if (!signal.aborted && enabled) updateProviders(providers);
}
function revalidateVisibleWorkspace() {
  if (document.visibilityState === 'visible') void refresh().catch(showError);
}
export function clearMediaWorkspace() {
  discovery.dispose();
  discovery = new RecommendationView();
  enabled = false;
  document.removeEventListener('visibilitychange', revalidateVisibleWorkspace);
  window.removeEventListener('online', revalidateVisibleWorkspace);
  controller?.abort();
  controller = null;
  for (const request of mappingRequests.values()) request.abort();
  mappingRequests.clear();
  mappingDrafts.clear();
  mappingSuggestions = false;
  uploadTransfer = null;
  window.clearTimeout(pollTimer);
  window.clearTimeout(filterTimer);
  disposeCharts();
  for (const dismiss of dialogs) dismiss();
  for (const url of objectURLs) URL.revokeObjectURL(url);
  objectURLs.clear();
  report = null;
  prime = null;
  importedSources.crunchyroll = null;
  importedSources.youtube = null;
  netflix = null;
  importSource = undefined;
  localImportID = '';
  busy = false;
  error = '';
  view = 'overview';
  filter = newFilter();
  resetPagination();
  attempted.clear();
  suspended.clear();
  resumed.clear();
  manageOpen = false;
  moreOpen = false;
  aboutOpen = false;
}
/** @param {MediaImportProvider|undefined} importProvider */
export async function hydrateMediaWorkspace(signal, currentLocale, importProvider) {
  enabled = true;
  locale = currentLocale;
  importSource = importProvider;
  const providers = await loadProviders(signal);
  if (signal.aborted || !enabled) return;
  updateProviders(providers);
  try {
    await advanceAnalysis(signal);
  } catch (failure) {
    if (failure.name === 'AbortError') throw failure;
    error = 'analysis_failed';
  }
  if (!importSource) await loadReport(signal);
  if (signal.aborted || !enabled) return;
  document.addEventListener('visibilitychange', revalidateVisibleWorkspace);
  window.addEventListener('online', revalidateVisibleWorkspace);
  schedulePoll();
}
function running() {
  const netflixPending = netflix?.building_generation;
  return Boolean(
    (prime?.building_generation && !reviewForProvider('prime-video') &&
      prime.building_generation.state !== 'failed') ||
      (netflixPending && netflixPending.state !== 'failed' &&
        (netflixPending.state !== 'awaiting_mapping' || reviewForProvider('netflix')?.review.id !== netflixPending.id))
  );
}
function schedulePoll() {
  window.clearTimeout(pollTimer);
  if (enabled && running())
    pollTimer = window.setTimeout(() => {
      void refresh().catch(showError);
    }, 750);
}
async function advanceAnalysis(signal) {
  let analysisChanged = false;
  try {
    const pending = prime?.building_generation;
    if (pending?.state === 'awaiting_confirmation') {
      const datasets = pending.preview.datasets
        .filter((dataset) => ['viewing', 'playback_details'].includes(dataset.id))
        .map((dataset) => dataset.id);
      if (!datasets.includes('viewing'))
        throw new Error('viewing dataset is required');
      analysisChanged = true;
      await confirmPrimeSelection(pending.id, datasets, '', signal);
      await reloadAnalysisProviders(signal);
    } else if (pending?.state === 'enriching' && !resumed.has(pending.id)) {
      resumed.add(pending.id);
      analysisChanged = true;
      await createPrimeGeneration(signal, {
        analysis_level: 'tmdb',
        source_generation_id: pending.source_generation_id,
        locale: pending.locale
      });
    }
  } catch (failure) {
    if (failure.name === 'AbortError') throw failure;
    error = 'analysis_failed';
  }
  if (signal.aborted || !enabled) return;
  for (const provider of ['netflix', 'prime-video']) {
    const snapshot = provider === 'netflix' ? netflix : prime;
    const active = snapshot?.active_generation;
    const failed =
      provider === 'netflix'
        ? snapshot?.latest_failed_generation
        : snapshot?.building_generation;
    if (
      !active ||
      active.analysis_level !== 'local' ||
      snapshot.building_generation ||
      suspended.has(provider) ||
      attempted.has(active.id)
    )
      continue;
    if (
      failed?.state === 'failed' &&
      failed.source_generation_id === active.id
    ) {
      error = 'analysis_failed';
      continue;
    }
    attempted.add(active.id);
    const configured =
      provider === 'netflix'
        ? snapshot.capabilities.tmdb_configured
        : snapshot.tmdb_configured;
    if (!configured) {
      error = 'analysis_failed';
      continue;
    }
    try {
      analysisChanged = true;
      if (provider === 'netflix')
        await createTMDBGeneration(
          active.id,
          LOCALE_TO_TITLE_LANGUAGE[locale],
          signal
        );
      else {
        const generation = await createPrimeGeneration(signal, {
          analysis_level: 'tmdb',
          source_generation_id: active.id,
          locale: LOCALE_TO_TITLE_LANGUAGE[locale]
        });
        resumed.add(generation.id);
      }
    } catch (failure) {
      if (failure.name === 'AbortError') throw failure;
      error = 'analysis_failed';
    }
  }
  if (analysisChanged) await reloadAnalysisProviders(signal);
}
async function refresh() {
  if (!enabled || busy) {
    schedulePoll();
    return;
  }
  controller?.abort();
  const request = new AbortController();
  controller = request;
  const providers = await loadProviders(request.signal);
  if (request.signal.aborted || !enabled) return;
  updateProviders(providers);
  try {
    await advanceAnalysis(request.signal);
  } catch (failure) {
    if (failure.name === 'AbortError') throw failure;
    error = 'analysis_failed';
  }
  if (request.signal.aborted || !enabled) return;
  if (!importSource) await loadReport(request.signal);
  if (request.signal.aborted || !enabled) return;
  if (view === 'recommendations') void discovery.refresh();
  redraw();
  schedulePoll();
}
async function loadReport(signal) {
  if (SNAPSHOT_PROVIDERS.some(provider => !importedSources[provider] && includesProvider(provider))) {
    clearExpandedTitles();
    report = null;
    if (error === 'request_failed') error = '';
    return;
  }
  try {
    let currentReport;
    try {
      currentReport = await getMediaReport(filter, signal, '', titlesCursor);
    } catch (failure) {
      if (signal.aborted || failure.code !== 'stale_cursor' || !titlesCursor) throw failure;
      resetPagination();
      currentReport = await getMediaReport(filter, signal);
    }
    if (signal.aborted || !enabled) return;
    if (
      report?.revision !== currentReport.revision ||
      JSON.stringify(report.filter) !== JSON.stringify(currentReport.filter) ||
      report.titles[0]?.id !== currentReport.titles[0]?.id
    ) clearExpandedTitles();
    report = currentReport;
    if (error === 'request_failed') error = '';
  } catch (failure) {
    if (signal.aborted || failure.name === 'AbortError') return;
    clearExpandedTitles();
    report = null;
    error = 'request_failed';
  }
}
function showError(failure) {
  if (!enabled || failure.name === 'AbortError') return;
  error = 'request_failed';
  if (view === 'recommendations') void discovery.refresh();
  redraw();
  schedulePoll();
}
function button(text, action, attributes = {}) {
  return element(
    'button',
    {
      type: 'button',
      class: 'button',
      'data-media-action': action,
      disabled: busy,
      ...attributes
    },
    text
  );
}
function field(text, id, node) {
  return element(
    'label',
    {class: 'field', for: id},
    element('span', {text}),
    node
  );
}
function input(id, name, value, type = 'text') {
  return element('input', {id, name, type, value});
}
function table(headers, rows, className = '') {
  return element(
    'div',
    {class: 'table-scroll', tabindex: '0'},
    element(
      'table',
      {class: className},
      element(
        'thead',
        {},
        element(
          'tr',
          {},
          ...headers.map((text) => element('th', {scope: 'col', text}))
        )
      ),
      element(
        'tbody',
        {},
        ...rows.map((row) =>
          element('tr', {}, ...row.map((value) => element('td', {}, value)))
        )
      )
    )
  );
}
function duration(seconds) {
  const minutes = Math.floor(seconds / 60);
  return `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
}
function number(value) {
  return new Intl.NumberFormat(locale).format(value);
}
function metric(text, value, key, note = '') {
  return element(
    'article',
    {},
    element('p', {class: 'kpi-label', text}),
    element('p', {
      class: 'kpi-value',
      'data-media-kpi': key,
      text: String(value)
    }),
    note ? element('small', {text: note}) : null
  );
}
/** @param {MediaImportProvider|undefined} importProvider @param {HTMLElement|null} instructions */
export function renderMediaWorkspace(common, currentLocale, onRender, importProvider, instructions) {
  locale = currentLocale;
  const copy = {...common, ...MEDIA_COPY[locale]};
  const activeProviders = [
    ['netflix', netflix],
    ['prime-video', prime],
    ...Object.entries(importedSources)
  ].filter(([, snapshot]) => snapshot?.active_generation);
  disposeCharts();
  redraw = () => {
    const active = document.activeElement;
    const restore = active?.closest('.media-workspace') &&
      (active instanceof HTMLInputElement || active.hasAttribute('data-media-history-focus') ||
        active.hasAttribute('data-media-mapping-field') || active.hasAttribute('data-media-mapping-focus'));
    const selection = restore && active instanceof HTMLInputElement
      ? [active.selectionStart, active.selectionEnd]
      : null;
    onRender();
    if (restore) {
      const replacement = document.getElementById(active.id);
      replacement?.focus({preventScroll: true});
      if (replacement instanceof HTMLInputElement && selection && selection[0] !== null && selection[1] !== null)
        replacement.setSelectionRange(selection[0], selection[1]);
    }
  };
  const root = element('div', {class: 'media-workspace'});
  root.append(
    element(
      'div',
      {class: 'page-heading'},
      element(
        'div',
        {},
        element('a', {
          class: 'back-link',
          href: '#catalog',
          text: `← ${copy.back_catalog}`
        }),
        element('h1', {text: importProvider ? `${copy.import} · ${providerName(importProvider)}` : copy.heading})
      ),
      importProvider ? renderImportActions(copy, importProvider) : element(
        'div',
        {class: 'page-heading-actions'},
        element('a', {class: 'button button-primary', href: catalogHash(VIEWING_HISTORY_ROUTE), text: copy.import}),
        button(copy.exportCombined, 'export', {
          disabled: busy || !report?.overview.source_record_count
        })
      )
    )
  );
  const latestNetflixFailure = netflix?.latest_failed_generation;
  const failedLocalImport = importProvider === 'netflix' && localImportID &&
    latestNetflixFailure?.id === localImportID ? latestNetflixFailure : null;
  const displayError = error || (failedLocalImport ? 'import_failed' : '');
  if (displayError) {
    const pendingImport = !uploadTransfer && [netflix?.building_generation, prime?.building_generation]
      .some(generation => generation?.analysis_level === 'local' && generation.state !== 'failed');
    const notices = {
      analysis_failed: copy.analysisFailed,
      invalid_files: copy.invalidFiles,
      revision_conflict: copy.revisionConflict,
      request_failed: copy.error_notice,
      import_failed: pendingImport ? copy.pendingImportFailed : copy.importFailed
    };
    const failure = displayError === 'import_failed' ? failedLocalImport?.failure : null;
    let text = notices[displayError];
    if (failure?.code === 'invalid_header')
      text = copy.invalidNetflixHeader;
    else if (failure?.row > 0)
      text = copy.invalidNetflixRow.replace('{row}', number(failure.row));
    root.append(element('p', {class: 'notice', role: 'alert', text}));
    if (displayError === 'analysis_failed')
      root.append(button(copy.retry, 'retry-analysis'));
  }
  for (const provider of SNAPSHOT_PROVIDERS) {
    if (inScope(provider) && !importedSources[provider])
      root.append(element('p', {
        class: 'notice',
        role: 'alert',
        text: copy.unavailableSources[provider]
      }));
  }
  const activeNetflix = netflix?.active_generation;
  const failedAnalysis =
    prime?.building_generation?.state === 'failed' ||
    Boolean(
      activeNetflix && netflix.latest_failed_generation?.analysis_level === 'tmdb' &&
        netflix.latest_failed_generation.source_generation_id === activeNetflix.id
    );
  if (failedAnalysis && !displayError)
    root.append(
      element('p', {
        class: 'notice',
        role: 'alert',
        text: copy.analysisFailed
      }),
      button(copy.retry, 'retry-analysis')
    );
  if (busy || running()) {
    const progress = element(
      'section',
      {
        class: 'panel media-processing',
        role: 'status',
        'aria-live': 'polite'
      },
      element('strong', {text: copy.analyzing}),
      element('progress', {'aria-label': copy.analyzing})
    );
    for (const [provider, snapshot] of [
      ['netflix', netflix],
      ['prime-video', prime]
    ])
      if (snapshot?.building_generation && !uploadTransfer && !reviewForProvider(provider))
        progress.append(
          button(
            `${copy.cancel} · ${providerName(provider)}`,
            `cancel-${provider}`,
            {disabled: false}
          )
        );
    if (uploadTransfer && !uploadTransfer.signal.aborted)
      progress.append(button(copy.cancel, 'cancel-upload', {disabled: false}));
    root.append(progress);
  }
  if (importProvider) {
    if (activeProviders.length) {
      const excluded = importProvider === 'netflix' ? activeNetflix?.excluded_untitled_rows : 0;
      const status = excluded
        ? copy.netflixImportSummary.replace('{imported}', number(activeNetflix.activity_count))
          .replace('{excluded}', number(excluded))
        : `${copy.imported} · ${providerName(importProvider)}`;
      root.append(element('p', {class: 'media-import-status', role: 'status', text: status}));
    }
    for (const draft of mappingDrafts.values())
      if (draft.review.provider === importProvider) root.append(renderImportMapping(draft, copy));
    root.append(instructions);
  } else if (!activeProviders.length) {
    root.append(element('p', {class: 'empty-copy', text: copy.empty}));
  } else {
    root.append(
      element(
        'div',
        {class: 'media-import-status'},
        element('span', {
          text: activeProviders
            .map(([provider]) => providerName(provider))
            .join(' + ')
        }),
        button(copy.manageFiles, 'manage-files', {
          class: 'button button-quiet'
        })
      )
    );
    if (manageOpen) root.append(renderManagement(copy, activeProviders));
    if (view !== 'recommendations') root.append(renderFilters(copy));
  }
  if (!importProvider) for (const draft of mappingDrafts.values()) root.append(element(
    'p', {class: 'media-mapping-review'},
    element('a', {href: mediaImportHash(draft.review.provider), text: `${copy.mappingReview} · ${providerName(draft.review.provider)}`})
  ));
  if (!importProvider && !activeProviders.length && view !== 'recommendations') {
    root.append(element('button',{type:'button',class:'button','data-media-view':'recommendations',text:copy.discovery.recommendations}));
  }
  if (!importProvider && ((report && activeProviders.length) || view === 'recommendations')) {
    const tabs = element('nav', {
      class: 'workspace-tabs',
      role: 'tablist',
      'aria-label': copy.heading
    });
    for (const name of (report && activeProviders.length ? VIEWS : [view]))
      tabs.append(
        element('button', {
          type: 'button',
          role: 'tab',
          id: `media-tab-${name}`,
          'aria-controls': `media-panel-${name}`,
          'aria-selected': name === view,
          'data-media-view': name,
          tabindex: name === view ? '0' : '-1',
          class: 'button',
          text: name === 'recommendations' ? copy.discovery.recommendations : copy[name]
        })
      );
    root.append(tabs);
    const panel = element('section', {
      id: `media-panel-${view}`,
      'data-media-panel': view,
      role: 'tabpanel',
      'aria-labelledby': `media-tab-${view}`
    });
    if (view === 'overview') {
      const overview = report.overview;
      const metrics = element(
        'div',
        {class: 'media-metrics', 'aria-live': 'polite'},
        metric(copy.activities, number(overview.activity_count), 'activities'),
        metric(
          copy.unique_titles,
          number(overview.unique_title_count),
          'titles'
        )
      );
      if (
        ['all', 'prime-video'].includes(filter.provider) &&
        report.sources.some((source) => source.provider === 'prime-video')
      )
        metrics.append(
          metric(
            copy.watchTime,
            duration(overview.recorded_seconds),
            'watch-time',
            'Prime Video'
          )
        );
      panel.append(metrics, dashboardCharts(overview, copy, locale));
    } else if (view === 'recommendations') {
      panel.append(discovery.render(copy.discovery, LOCALE_TO_TITLE_LANGUAGE[locale], redraw, providerName));
    } else renderHistory(panel, copy);
    root.append(panel, renderAbout(copy));
  }
  root.addEventListener('click', (event) => {
    const target = /** @type {Element} */ (event.target);
    const tab = target.closest('[data-media-view]');
    if (tab) {
      view = tab.getAttribute('data-media-view');
      if (view !== 'history') clearExpandedTitles();
      if (view !== 'recommendations') discovery.close();
      redraw();
      document.getElementById(`media-tab-${view}`)?.focus();
      return;
    }
    const provider = target.closest('[data-media-provider]');
    if (provider) {
      filter = {
        ...filter,
        provider: provider.getAttribute('data-media-provider')
      };
      resetPagination();
      void refresh().catch(showError);
      return;
    }
    const mappingAction = target.closest('[data-media-mapping-action]');
    if (mappingAction) {
      void performMapping(mappingAction.getAttribute('data-media-mapping-action'),
        mappingAction.closest('[data-media-review]').getAttribute('data-media-review'),
        mappingAction.getAttribute('data-media-dataset') || '').catch(showError);
      return;
    }
    const action = target.closest('[data-media-action]');
    if (action)
      void perform(action.getAttribute('data-media-action'), copy).catch(
        showError
      );
  });
  root.addEventListener('input', (event) => {
    const target = /** @type {HTMLInputElement} */ (event.target);
    if (!target.matches('[data-media-filter]')) return;
    filter = {...filter, [target.name]: target.value};
    resetPagination();
    window.clearTimeout(filterTimer);
    filterTimer = window.setTimeout(() => {
      void refresh().catch(showError);
    }, 250);
  });
  root.addEventListener('change', (event) => {
    const target = /** @type {HTMLInputElement} */ (event.target);
    const mappingField = target.getAttribute('data-media-mapping-field');
    const draft = mappingDrafts.get(target.closest('[data-media-review]')?.getAttribute('data-media-review'));
    if (mappingField && draft) {
      draft.datasets[target.getAttribute('data-media-dataset')][mappingField] = target.value === '' ? null : Number(target.value);
      draft.error = null;
      redraw();
      document.getElementById(target.id)?.focus({preventScroll: true});
    } else if (draft && target.hasAttribute('data-media-mapping-consent')) {
      const datasetID = target.getAttribute('data-media-mapping-consent');
      if (target.checked) draft.confirmedFieldNames.add(datasetID);
      else draft.confirmedFieldNames.delete(datasetID);
      redraw();
    } else if (importProvider && target.id === MEDIA_FILE_INPUT && target.files?.length) {
      void uploadFile(target.files[0], importProvider).catch(showError);
    } else if (target.matches('select[data-media-filter]')) {
      filter = {...filter, [target.name]: target.value};
      resetPagination();
      void refresh().catch(showError);
    }
  });
  root.querySelector('.media-more')?.addEventListener('toggle', (event) => {
    moreOpen = /** @type {HTMLDetailsElement} */ (event.target).open;
  });
  root.querySelector('.media-about')?.addEventListener('toggle', (event) => {
    aboutOpen = /** @type {HTMLDetailsElement} */ (event.target).open;
  });
  queueMicrotask(() => {
    if (root.isConnected && enabled)
      disposeCharts = observeDashboardCharts(root);
  });
  return root;
}

/** @param {import('./api.js').ImportReview} review */
function reviewKey(review) { return `${review.provider}:${review.id}`; }
/** @param {string} provider */
function reviewForProvider(provider) {
  return [...mappingDrafts.values()].find(draft => draft.review.provider === provider);
}
/** @param {MappingDraft} draft */
function validMapping(draft) {
  return draft.review.datasets.every(dataset => {
    const values = draft.datasets[dataset.id];
    const selected = Object.values(values).filter(value => value !== null);
    return dataset.fields.every(field => !field.required || values[field.id] !== null) &&
      dataset.required_groups.every(group => group.some(fieldID => values[fieldID] !== null)) &&
      new Set(selected).size === selected.length;
  });
}
/** @param {MappingDraft} draft */
function renderImportMapping(draft, copy) {
  const key = reviewKey(draft.review);
  const prefix = `media-mapping-${draft.review.id}`;
  const working = draft.operation.kind !== 'idle';
  const panel = element('section', {
    class: 'panel media-column-mapping', 'data-media-review': key,
    'data-media-review-provider': draft.review.provider,
    'aria-labelledby': `${prefix}-heading`
  },
    element('h2', {id: `${prefix}-heading`, text: `${copy.mappingHeading} · ${providerName(draft.review.provider)}`}),
    element('p', {id: `${prefix}-instructions`, text: copy.mappingInstructions})
  );
  if (mappingSuggestions) panel.append(element('p', {class: 'panel-copy', text: copy.mappingDisclosure}));
  for (const dataset of draft.review.datasets) {
    const datasetPrefix = `${prefix}-${dataset.id}`;
    const group = element('fieldset', {'data-media-mapping-dataset': dataset.id},
      element('legend', {text: dataset.label}),
      element('p', {class: 'panel-copy', text: copy.mappingSample.replace('{rows}', number(dataset.profile.sampled_rows))})
    );
    const fields = element('div', {class: 'media-mapping-fields'});
    for (const spec of dataset.fields) {
      const id = `${datasetPrefix}-${spec.id}`;
      const hintID = `${id}-hint`;
      const select = element('select', {
        id, 'data-media-mapping-field': spec.id, 'data-media-dataset': dataset.id,
        disabled: working, 'aria-describedby': `${prefix}-instructions ${hintID}`,
        'aria-required': String(spec.required)
      });
      select.append(element('option', {value: '', selected: draft.datasets[dataset.id][spec.id] === null, text: copy.mappingUnassigned}));
      for (const column of dataset.profile.columns) select.append(element('option', {
        value: String(column.id), selected: draft.datasets[dataset.id][spec.id] === column.id,
        text: `${number(column.id + 1)} · ${column.name || copy.mappingUnnamed}`
      }));
      const label = draft.review.provider === 'netflix'
        ? ({title: copy.mappingTitle, date: copy.mappingDate, base_title: copy.mappingBaseTitle})[spec.id] || spec.label
        : spec.label;
      const control = field(spec.required ? `${label} · ${copy.mappingRequired}` : label, id, select);
      control.append(element('small', {id: hintID, text: spec.meaning}));
      fields.append(control);
    }
    group.append(fields);
    for (const required of dataset.required_groups) group.append(element('p', {class: 'panel-copy',
      text: copy.mappingRequiredGroup.replace('{fields}', required.map(id => dataset.fields.find(spec => spec.id === id).label).join(' / '))
    }));
    group.append(table(
      [copy.mappingColumn, copy.mappingValues, 'M/D/YY', 'YYYY-MM-DD', copy.mappingTimestamps],
      dataset.profile.columns.map(column => [
        `${number(column.id + 1)} · ${column.name || copy.mappingUnnamed}`,
        number(column.non_empty), number(column.mdy_dates), number(column.iso_dates), number(column.timestamps)
      ]), 'media-mapping-profile'
    ));
    if (draft.error?.datasetID === dataset.id) group.append(element('p', {role: 'alert', text: copy[draft.error.key]}));
    if (mappingSuggestions) {
      const confirmed = draft.confirmedFieldNames.has(dataset.id);
      group.append(
        element('label', {class: 'media-mapping-consent'},
          element('input', {
            id: `${datasetPrefix}-field-names`, type: 'checkbox',
            'data-media-mapping-consent': dataset.id, checked: confirmed, disabled: working
          }),
          element('span', {text: copy.mappingConfirmFieldNames})
        ),
        mappingButton(
          draft.operation.kind === 'suggesting' && draft.operation.datasetID === dataset.id ? copy.loading : copy.mappingSuggest,
          'suggest', {id: `${datasetPrefix}-suggest`, 'data-media-dataset': dataset.id, disabled: working || !confirmed}
        )
      );
    }
    panel.append(group);
  }
  if (draft.error && !draft.error.datasetID) panel.append(element('p', {role: 'alert', text: copy[draft.error.key]}));
  panel.append(element('div', {class: 'page-heading-actions'},
    mappingButton(draft.operation.kind === 'confirming' ? copy.loading : copy.mappingConfirm, 'confirm', {
      id: `${prefix}-confirm`, class: 'button button-primary', disabled: working || !validMapping(draft)
    }),
    mappingButton(copy.cancel, 'cancel', {id: `${prefix}-cancel`, disabled: draft.operation.kind === 'cancelling'})
  ));
  return panel;
}
function mappingButton(text, action, attributes) {
  return element('button', {type: 'button', class: 'button', text,
    'data-media-mapping-action': action, 'data-media-mapping-focus': '', ...attributes});
}
/** @param {string} action @param {string} key @param {string} datasetID */
async function performMapping(action, key, datasetID) {
  const draft = mappingDrafts.get(key);
  if (!draft || (action !== 'cancel' && draft.operation.kind !== 'idle') || (action === 'confirm' && !validMapping(draft))) return;
  const fieldNamesConfirmed = draft.confirmedFieldNames.has(datasetID);
  if (action === 'suggest' && !fieldNamesConfirmed) return;
  const focusID = document.activeElement?.id || '';
  mappingRequests.get(key)?.abort();
  const request = new AbortController();
  mappingRequests.set(key, request);
  draft.operation = action === 'suggest' ? {kind: 'suggesting', datasetID}
    : action === 'confirm' ? {kind: 'confirming'} : {kind: 'cancelling'};
  draft.error = null;
  redraw();
  try {
    if (action === 'suggest') {
      const dataset = draft.review.datasets.find(value => value.id === datasetID);
      const values = await getImportMappingSuggestions(draft.review, dataset, fieldNamesConfirmed, request.signal);
      if (!request.signal.aborted) draft.datasets[datasetID] = values;
    } else {
      if (action === 'confirm') await setImportColumnMapping(draft.review, draft.datasets, request.signal);
      else await cancelImportReview(draft.review, request.signal);
      if (!request.signal.aborted) {
        if (draft.review.provider === 'netflix') localImportID = action === 'confirm' ? draft.review.id : '';
        error = '';
        await refresh();
        if (enabled && importSource === draft.review.provider && !mappingDrafts.has(key) && document.activeElement === document.body) {
          const next = document.querySelector(`[data-media-import="${draft.review.provider}"]`) || document.querySelector('.media-import-actions a');
          if (next instanceof HTMLElement) next.focus({preventScroll: true});
        }
      }
    }
  } catch (failure) {
    if (!request.signal.aborted) draft.error = action === 'suggest'
      ? {key: 'mappingSuggestionFailed', datasetID} : {key: action === 'cancel' ? 'mappingCancelFailed' : 'mappingImportFailed'};
  } finally {
    if (!request.signal.aborted && mappingDrafts.get(key) === draft) {
      draft.operation = {kind: 'idle'};
      mappingRequests.delete(key);
      redraw();
      if (document.activeElement === document.body) document.getElementById(focusID)?.focus({preventScroll: true});
    }
  }
}

/** @param {MediaImportProvider} provider */
function renderImportActions(copy, provider) {
  const pending = provider === 'netflix' ? netflix?.building_generation
    : provider === 'prime-video' ? prime?.building_generation : null;
  const actions = element('div', {class: 'page-heading-actions'});
  if (!busy && !pending && !reviewForProvider(provider)) actions.append(renderUpload(copy, provider));
  actions.append(element('a', {
    class: 'button', href: DASHBOARD_HASH, text: copy.viewDashboard,
    'aria-describedby': 'media-dashboard-description'
  }));
  return element('div', {class: 'media-import-actions'}, actions,
    element('small', {id: 'media-dashboard-description', text: copy.dashboardDescription})
  );
}

/** @param {MediaImportProvider} provider */
function renderUpload(copy, provider) {
  const archive = provider === 'prime-video' || provider === 'youtube';
  const files = element('input', {
    id: MEDIA_FILE_INPUT,
    type: 'file',
    accept: archive ? ZIP_INPUT : CSV_INPUT,
    'aria-label': copy.importFormats[provider],
    hidden: true
  });
  const upload = element('button', {
    type: 'button', class: 'button button-primary', 'data-media-import': provider,
    text: archive ? copy.uploadZIP : copy.uploadCSV
  });
  upload.addEventListener('click', () => files.click());
  return element('span', {class: 'media-upload-control'}, upload, files);
}
function renderFilters(copy) {
  const root = element('section', {
    class: 'media-filters',
    'aria-label': copy.filters
  });
  const services = element('div', {
    class: 'media-services',
    'aria-label': copy.provider
  });
  for (const [id, name] of [
    ['all', copy.allServices],
    ...Object.entries(PROVIDER_NAMES)
  ])
    services.append(
      element('button', {
        type: 'button',
        class: 'button',
        'data-media-provider': id,
        'aria-pressed': filter.provider === id,
        text: name
      })
    );
  const title = input('media-title-filter', 'title', filter.title, 'search');
  title.setAttribute('data-media-filter', '');
  title.setAttribute('placeholder', copy.titleFilter);
  const dates = element(
    'details',
    {class: 'media-more', open: moreOpen ? true : undefined},
    element('summary', {text: copy.moreFilters})
  );
  const type = element('select', {
    id: 'media-type',
    name: 'media_type',
    'data-media-filter': ''
  });
  for (const [id, name] of [
    ['all', copy.allTitles],
    ['movie', copy.films],
    ['series', copy.series],
    ['unknown', copy.unknown]
  ])
    type.append(
      element('option', {
        value: id,
        selected: filter.media_type === id,
        text: name
      })
    );
  const start = input('media-start', 'start_date', filter.start_date, 'date'),
    end = input('media-end', 'end_date', filter.end_date, 'date');
  start.setAttribute('data-media-filter', '');
  end.setAttribute('data-media-filter', '');
  const timezone = input('media-timezone', 'timezone', filter.timezone);
  timezone.setAttribute('data-media-filter', '');
  dates.append(
    element(
      'div',
      {class: 'media-advanced'},
      field(copy.start_date, 'media-start', start),
      field(copy.end_date, 'media-end', end),
      field(copy.type, 'media-type', type),
      field(copy.timezone, 'media-timezone', timezone)
    )
  );
  root.append(
    services,
    field(copy.titleFilter, 'media-title-filter', title),
    dates
  );
  if (
    filter.title ||
    filter.start_date ||
    filter.end_date ||
    filter.media_type !== 'all' ||
    filter.timezone !== 'UTC'
  )
    root.append(
      button(copy.clear_filters, 'clear-filters', {
        class: 'button button-quiet'
      })
    );
  return root;
}
function renderHistory(panel, copy) {
  const currentReport = report;
  if (!currentReport.titles.length) {
    panel.append(element('p', {class: 'empty-copy', text: copy.empty_results}));
    return;
  }
  const titles = element('ul', {class: 'media-history-titles'});
  for (const title of currentReport.titles) {
    titles.append(element('li', {}, renderHistoryTitle(title, currentReport, copy)));
  }
  panel.append(
    titles,
    element(
      'div',
      {class: 'media-pagination'},
      button(copy.previous, 'previous', {disabled: busy || !titleCursors.length}),
      button(copy.next, 'next', {disabled: busy || !currentReport.next_titles_cursor})
    )
  );
}

/** @param {MediaTitle} title @param {MediaReport} currentReport */
function renderHistoryTitle(title, currentReport, copy) {
  const id = `media-history-${title.id}`;
  const summary = element(
    'summary',
    {id, 'data-media-history-focus': ''},
    element('strong', {text: title.title || copy.unknownTitle}),
    element(
      'small',
      {class: 'media-history-meta'},
      element('span', {text: copy[title.media_type]}),
      element('span', {text: title.providers.map(providerName).join(' · ')}),
      element('time', {datetime: title.latest_date, text: title.latest_date}),
      element('span', {text: `${copy.activities} ${number(title.activities)}`})
    )
  );
  const contents = element('div', {class: 'media-history-entries'});
  const disclosure = document.createElement('details');
  disclosure.className = 'media-history-title';
  disclosure.setAttribute('data-media-history-title', title.media_type);
  disclosure.append(summary, contents);
  const renderEntries = () => {
    const entries = expandedTitles.get(title.id);
    if (!disclosure.open || !entries) return;
    const controlID = `${id}-load`;
    const restore = document.activeElement?.id === controlID;
    contents.replaceChildren();
    if (entries.records.length) contents.append(renderHistoryEntries(entries.records, copy));
    if (entries.failed) contents.append(element('p', {role: 'alert', text: copy.error_notice}));
    if (entries.request && !entries.records.length && !entries.next)
      contents.append(element('p', {role: 'status', text: copy.loading}));
    let control = null;
    if (entries.next || entries.failed) {
      control = element('button', {
        id: controlID,
        type: 'button',
        class: 'button button-quiet',
        'data-media-history-focus': '',
        'aria-disabled': String(Boolean(entries.request)),
        text: entries.request ? copy.loading : entries.failed ? copy.retry : copy.load_more
      });
      control.addEventListener('click', () => void loadHistoryEntries(title.id, entries, currentReport));
      contents.append(control);
    }
    if (restore) (control ?? summary).focus({preventScroll: true});
  };
  const openEntries = expandedTitles.get(title.id);
  if (openEntries) {
    disclosure.open = true;
    openEntries.render = renderEntries;
    renderEntries();
  }
  disclosure.addEventListener('toggle', () => {
    if (!disclosure.isConnected) return;
    const entries = expandedTitles.get(title.id);
    if (disclosure.open && !entries) {
      const opened = {records: [], next: '', failed: false, request: null, render: renderEntries};
      expandedTitles.set(title.id, opened);
      void loadHistoryEntries(title.id, opened, currentReport);
    } else if (!disclosure.open && entries) {
      entries.request?.abort();
      expandedTitles.delete(title.id);
      contents.replaceChildren();
    }
  });
  return disclosure;
}

/** @param {string} titleID @param {HistoryEntries} entries @param {MediaReport} currentReport */
async function loadHistoryEntries(titleID, entries, currentReport) {
  if (entries.request) return;
  const request = new AbortController();
  entries.request = request;
  entries.failed = false;
  entries.render();
  try {
    const reportProvider = currentReport.filter.provider;
    const titleProvider = titleID.split(':', 1)[0];
    const provider = reportProvider === 'all' && Object.hasOwn(PROVIDER_NAMES, titleProvider)
      ? titleProvider : reportProvider;
    const page = await getMediaReport({...currentReport.filter, provider, title_id: titleID}, request.signal, entries.next);
    if (request.signal.aborted) return;
    const parentGeneration = currentReport.sources.find(source => source.provider === provider)?.generation_id;
    const sameRevision = provider === reportProvider ? page.revision === currentReport.revision
      : page.sources.some(source => source.provider === provider && source.generation_id === parentGeneration);
    if (!sameRevision) {
      entries.failed = true;
      void refresh().catch(showError);
      return;
    }
    entries.records.push(...page.records);
    entries.next = page.next_cursor;
  } catch (failure) {
    if (request.signal.aborted) return;
    entries.failed = true;
    if (failure.code === 'stale_cursor') void refresh().catch(showError);
  } finally {
    if (!request.signal.aborted) {
      entries.request = null;
      entries.render();
    }
  }
}

/** @param {MediaActivity[]} records */
function renderHistoryEntries(records, copy) {
  return table(
      [copy.title, copy.date, copy.provider, copy.watchTime, copy.details],
      records.map((record) => [
        record.episode_title || record.title || copy.unknownTitle,
        record.date,
        providerName(record.provider),
        record.recorded_seconds === null
          ? copy.unknown
          : duration(record.recorded_seconds),
        element(
          'details',
          {},
          element('summary', {text: copy.details}),
          table(
            [copy.title, copy.outcome],
            [
              [copy.sourceFile, record.source.file],
              [copy.sourceRow, String(record.source.row)],
              [copy.title, record.raw_title],
              ...(record.provider === 'crunchyroll' ? [
                [copy.collection, record.source.collection],
                [copy.sourceStatus, record.source.status],
                [copy.sourceFormat, record.source.format]
              ] : []),
              ...((record.provider === 'crunchyroll' || record.provider === 'youtube') && record.source.url ? [
                [copy.sourceLink, element('a', {
                  href: record.source.url,
                  target: '_blank',
                  rel: 'noreferrer',
                  text: providerName(record.provider)
                })]
              ] : []),
              [copy.devices, record.device || copy.unknown],
              [copy.audioLanguages, record.audio_language || copy.unknown],
              [copy.subtitleLanguages, record.subtitle_language || copy.unknown]
            ]
          )
        )
      ]),
      'media-records'
  );
}
function renderManagement(copy, activeProviders) {
  const root = element('section', {
    class: 'panel media-management',
    'aria-label': copy.manageFiles
  });
  for (const [provider, snapshot] of activeProviders)
    root.append(
      element(
        'div',
        {class: 'media-file'},
        element(
          'span',
          {},
          element('strong', {text: providerName(provider)}),
          element('small', {
            text: snapshot.active_generation.profile_label || ''
          })
        ),
        element('a', {class: 'button', href: mediaImportHash(provider), text: copy.replaceFile}),
        button(copy.deleteData, `delete-${provider}`, {
          class: 'button button-danger'
        })
      )
    );
  return root;
}
function renderAbout(copy) {
  const details = element(
    'details',
    {class: 'media-about', open: aboutOpen ? true : undefined},
    element('summary', {text: copy.aboutReport}),
    element('p', {text: copy.sourceNote}),
    element('p', {text: copy.watchNote}),
    element('p', {text: copy.timeNote}),
    report.sources.some((source) => source.provider === 'crunchyroll')
      ? element('p', {text: copy.crunchyrollNote})
      : null,
    report.sources.some((source) => source.provider === 'youtube')
      ? element('p', {text: copy.youtubeNote})
      : null,
    table(
      [copy.provider, copy.source_rows, copy.start_date, copy.end_date],
      report.sources.map((source) => [
        providerName(source.provider),
        String(source.records),
        source.start_date,
        source.end_date
      ])
    ),
    table(
      [copy.exclusions, copy.count],
      report.overview.exclusions.map((item) => [
        copy[item.label] || copy.unknown,
        String(item.count)
      ])
    )
  );
  return details;
}
async function confirmDeletion(copy, provider) {
  return new Promise((resolve) => {
    const trigger = document.activeElement;
    const dialog = element(
      'dialog',
      {'aria-label': copy.deleteData},
      element('h2', {
        text: `${copy.deleteData} · ${providerName(provider)}?`
      }),
      element('p', {text: copy.deleteBody})
    );
    const cancel = button(copy.cancel, 'unused', {disabled: false}),
      accept = button(copy.deleteData, 'unused', {
        class: 'button button-danger',
        disabled: false,
        'data-media-confirm': 'true'
      });
    dialog.append(cancel, accept);
    const complete = (accepted) => {
      dialogs.delete(dismiss);
      dialog.close();
      dialog.remove();
      if (trigger instanceof HTMLElement && trigger.isConnected)
        trigger.focus();
      resolve(accepted);
    };
    const dismiss = () => complete(false);
    dialogs.add(dismiss);
    cancel.addEventListener('click', dismiss);
    accept.addEventListener('click', () => complete(true));
    dialog.addEventListener('cancel', (event) => {
      event.preventDefault();
      dismiss();
    });
    document.body.append(dialog);
    dialog.showModal();
    cancel.focus();
  });
}
/** @param {File} file @param {MediaImportProvider} provider */
async function uploadFile(file, provider) {
  if (busy || !enabled) return;
  busy = true;
  error = '';
  if (provider === 'netflix') localImportID = '';
  controller?.abort();
  const request = new AbortController();
  const transfer = new AbortController();
  const stopTransfer = () => transfer.abort();
  request.signal.addEventListener('abort', stopTransfer, {once: true});
  controller = request;
  uploadTransfer = transfer;
  let cancelPending;
  let refreshNeeded = false;
  redraw();
  try {
    const formatError = await importFormatError(file, provider);
    if (transfer.signal.aborted) return;
    if (formatError) {
      error = formatError;
      return;
    }
    refreshNeeded = true;
    suspended.delete(provider);
    if (provider === 'netflix') {
      const generation = await createLocalGeneration(request.signal);
      cancelPending = () => cancelGeneration(generation.id, request.signal);
      if (transfer.signal.aborted) return;
      localImportID = generation.id;
      netflix = {...netflix, building_generation: generation};
      redraw();
      await uploadViewingActivity(generation.id, file, transfer.signal);
    } else if (provider === 'prime-video') {
      const generation = await createPrimeGeneration(request.signal);
      cancelPending = () => cancelPrimeGeneration(generation.id, request.signal);
      if (transfer.signal.aborted) return;
      prime = {...prime, building_generation: generation};
      redraw();
      await uploadPrimeArchive(generation.id, file, transfer.signal);
    } else {
      const current = importedSources[provider] || await getHistoryProvider(provider, transfer.signal);
      if (transfer.signal.aborted) return;
      const imported = await uploadHistorySnapshot(provider, file, current.revision, transfer.signal);
      if (transfer.signal.aborted) return;
      if (!('review' in imported)) importedSources[provider] = imported;
    }
    if (transfer.signal.aborted) return;
    cancelPending = null;
  } catch (failure) {
    if (transfer.signal.aborted || failure.name === 'AbortError') return;
    error = failure.status === 412 ? 'revision_conflict' : failure.status === 422 ? 'invalid_files' : 'import_failed';
  } finally {
    request.signal.removeEventListener('abort', stopTransfer);
    // Keep the create request alive after Cancel so cleanup targets its exact generation.
    if (controller === request && transfer.signal.aborted && cancelPending) {
      try {
        await cancelPending();
      } catch (failure) {
        if (!request.signal.aborted && failure.status !== 404) error = 'import_failed';
      }
    }
    if (controller === request) {
      busy = false;
      uploadTransfer = null;
      redraw();
      if (refreshNeeded || transfer.signal.aborted) await refresh();
    }
  }
}
/** @param {File} file @param {MediaImportProvider} provider */
async function importFormatError(file, provider) {
  const name = file.name.toLowerCase();
  if (provider === 'prime-video' || provider === 'youtube')
    return name.endsWith('.zip') ? '' : 'invalid_files';
  if (!name.endsWith('.csv')) return 'invalid_files';
  return '';
}

async function perform(action, copy) {
  if (action === 'cancel-upload') {
    if (uploadTransfer) {
      uploadTransfer.abort();
      redraw();
    }
    return;
  }
  if (action === 'manage-files') {
    manageOpen = !manageOpen;
    redraw();
    return;
  }
  if (action === 'clear-filters') {
    window.clearTimeout(filterTimer);
    filter = newFilter();
    resetPagination();
    await refresh();
    return;
  }
  if (action === 'next' || action === 'previous') {
    if (action === 'next') {
      if (!report?.next_titles_cursor || titlesCursor === report.next_titles_cursor) return;
      titleCursors.push(titlesCursor);
      titlesCursor = report.next_titles_cursor;
    } else {
      if (!titleCursors.length) return;
      titlesCursor = titleCursors.pop();
    }
    clearExpandedTitles();
    await refresh();
    return;
  }
  if (busy && (uploadTransfer || !action.startsWith('cancel-'))) return;
  const provider = action.replace(/^(delete|cancel)-/, '');
  const deletionRevision = importedSources[provider]?.revision;
  if (action.startsWith('delete-')) {
    if (!(await confirmDeletion(copy, provider)) || !enabled || busy) return;
  }
  controller?.abort();
  const request = new AbortController();
  controller = request;
  busy = true;
  error = '';
  redraw();
  try {
    if (action.startsWith('cancel-')) {
      suspended.add(provider);
      const id = (provider === 'netflix' ? netflix : prime).building_generation
        .id;
      if (provider === 'netflix') await cancelGeneration(id, request.signal);
      else await cancelPrimeGeneration(id, request.signal);
    } else if (action.startsWith('delete-')) {
      suspended.add(provider);
      if (provider === 'netflix') await deleteNetflixProvider(request.signal);
      else if (provider === 'prime-video') await deletePrimeProvider(request.signal);
      else if (provider === 'crunchyroll' || provider === 'youtube')
        await deleteHistoryProvider(provider, deletionRevision, request.signal);
    } else if (action === 'retry-analysis') {
      suspended.clear();
      attempted.clear();
      resumed.clear();
      if (prime?.building_generation?.state === 'failed')
        await cancelPrimeGeneration(
          prime.building_generation.id,
          request.signal
        );
      for (const snapshot of [netflix, prime])
        if (snapshot?.active_generation)
          attempted.delete(snapshot.active_generation.id);
      if (
        netflix?.active_generation?.analysis_level === 'local' &&
        !netflix?.building_generation
      )
        netflix = {...netflix, latest_failed_generation: null};
      const providers = await loadProviders(request.signal);
      if (request.signal.aborted || !enabled) return;
      updateProviders(providers);
      if (
        netflix?.active_generation?.analysis_level === 'local' &&
        !netflix?.building_generation &&
        netflix.capabilities.tmdb_configured
      ) {
        attempted.add(netflix.active_generation.id);
        await createTMDBGeneration(
          netflix.active_generation.id,
          LOCALE_TO_TITLE_LANGUAGE[locale],
          request.signal
        );
      }
      await advanceAnalysis(request.signal);
    } else if (action === 'export') {
      const blob = await exportMediaCSV(filter, request.signal);
      const url = URL.createObjectURL(blob);
      objectURLs.add(url);
      const link = element('a', {href: url, download: 'viewing-history.csv'});
      document.body.append(link);
      link.click();
      link.remove();
      window.setTimeout(() => {
        URL.revokeObjectURL(url);
        objectURLs.delete(url);
      }, 1000);
    }
  } catch (failure) {
    if (failure.name === 'AbortError') return;
    error = failure.status === 412 ? 'revision_conflict' : 'analysis_failed';
  } finally {
    if (controller === request) busy = false;
  }
  if (!request.signal.aborted && enabled) {
    resetPagination();
    await refresh();
  }
}
