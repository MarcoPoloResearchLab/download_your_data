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
  deleteCrunchyrollProvider,
  exportMediaCSV,
  getMediaReport,
  getNetflixProvider,
  getPrimeProvider,
  getCrunchyrollProvider,
  uploadCrunchyrollHistory,
  uploadPrimeArchive,
  uploadViewingActivity
} from './api.js';
import {element} from './dom.js';
import {MEDIA_COPY} from './media-copy.js';
import {dashboardCharts, observeDashboardCharts} from './media-charts.js';
import {CRUNCHYROLL_PROVIDER} from './routing.js';

/** @type {import('./api.js').MediaReport|null} */
let report = null;
/** @typedef {import('./api.js').MediaReport} MediaReport */
/** @typedef {import('./api.js').MediaTitle} MediaTitle */
/** @typedef {import('./api.js').MediaActivity} MediaActivity */
/** @typedef {{records: MediaActivity[], next: string, failed: boolean, request: AbortController|null, render: () => void}} HistoryEntries */
/** @type {Map<string, HistoryEntries>} */
const expandedTitles = new Map();
/** @type {import('./api.js').PrimeSnapshot|null} */
let prime = null;
/** @type {import('./api.js').CrunchyrollSnapshot|null} */
let crunchyroll = null;
let netflix = null;
let filter = newFilter();
let view = 'overview',
  busy = false,
  error = '',
  enabled = false,
  uploadOpen = false,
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
const VIEWS = ['overview', 'history'];
const MEDIA_FILE_INPUT = 'media-files';
const CRUNCHYROLL_FILE_INPUT = 'crunchyroll-file';
const PROVIDER_NAMES = Object.freeze({
  netflix: 'Netflix',
  'prime-video': 'Prime Video',
  crunchyroll: 'Crunchyroll'
});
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
function updateProviders([nextPrime, nextNetflix, nextCrunchyroll]) {
  const revisions = [
    ['prime-video', prime?.active_generation?.id, nextPrime.active_generation?.id],
    ['netflix', netflix?.active_generation?.id, nextNetflix.active_generation?.id],
    [CRUNCHYROLL_PROVIDER, crunchyroll?.revision, nextCrunchyroll?.revision]
  ];
  if (revisions.some(([provider, previous, next]) =>
    includesProvider(provider) && previous !== next
  ))
    resetPagination();
  [prime, netflix, crunchyroll] = [nextPrime, nextNetflix, nextCrunchyroll];
}
function loadProviders(signal) {
  return Promise.all([
    getPrimeProvider(signal),
    getNetflixProvider(signal),
    getCrunchyrollProvider(signal).catch((failure) => {
      if (signal.aborted || failure.name === 'AbortError') throw failure;
      return null;
    })
  ]);
}
async function reloadAnalysisProviders(signal) {
  const [nextPrime, nextNetflix] = await Promise.all([
    getPrimeProvider(signal),
    getNetflixProvider(signal)
  ]);
  if (!signal.aborted && enabled)
    updateProviders([nextPrime, nextNetflix, crunchyroll]);
}
function revalidateVisibleWorkspace() {
  if (document.visibilityState === 'visible') void refresh().catch(showError);
}
export function clearMediaWorkspace() {
  enabled = false;
  document.removeEventListener('visibilitychange', revalidateVisibleWorkspace);
  window.removeEventListener('online', revalidateVisibleWorkspace);
  controller?.abort();
  controller = null;
  uploadTransfer = null;
  window.clearTimeout(pollTimer);
  window.clearTimeout(filterTimer);
  disposeCharts();
  for (const dismiss of dialogs) dismiss();
  for (const url of objectURLs) URL.revokeObjectURL(url);
  objectURLs.clear();
  report = null;
  prime = null;
  crunchyroll = null;
  netflix = null;
  busy = false;
  error = '';
  view = 'overview';
  filter = newFilter();
  resetPagination();
  attempted.clear();
  suspended.clear();
  resumed.clear();
  uploadOpen = false;
  manageOpen = false;
  moreOpen = false;
  aboutOpen = false;
}
export async function hydrateMediaWorkspace(signal, currentLocale, importProvider) {
  enabled = true;
  locale = currentLocale;
  const providers = await loadProviders(signal);
  if (signal.aborted || !enabled) return;
  updateProviders(providers);
  if (importProvider === CRUNCHYROLL_PROVIDER) uploadOpen = true;
  try {
    await advanceAnalysis(signal);
  } catch (failure) {
    if (failure.name === 'AbortError') throw failure;
    error = 'analysis_failed';
  }
  await loadReport(signal);
  if (signal.aborted || !enabled) return;
  document.addEventListener('visibilitychange', revalidateVisibleWorkspace);
  window.addEventListener('online', revalidateVisibleWorkspace);
  schedulePoll();
}
function running() {
  return Boolean(
    (prime?.building_generation &&
      prime.building_generation.state !== 'failed') ||
      (netflix?.building_generation &&
        netflix.building_generation.state !== 'failed')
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
  await loadReport(request.signal);
  if (request.signal.aborted || !enabled) return;
  redraw();
  schedulePoll();
}
async function loadReport(signal) {
  if (!crunchyroll && includesProvider(CRUNCHYROLL_PROVIDER)) {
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
export function renderMediaWorkspace(common, currentLocale, onRender) {
  locale = currentLocale;
  const copy = {...common, ...MEDIA_COPY[locale]};
  const activeProviders = [
    ['netflix', netflix],
    ['prime-video', prime],
    [CRUNCHYROLL_PROVIDER, crunchyroll]
  ].filter(([, snapshot]) => snapshot?.active_generation);
  disposeCharts();
  redraw = () => {
    const active = document.activeElement;
    const restore = active?.closest('.media-workspace') &&
      (active instanceof HTMLInputElement || active.hasAttribute('data-media-history-focus'));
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
        element('h1', {text: copy.heading})
      ),
      element(
        'div',
        {class: 'page-heading-actions'},
        button(copy.addFiles, 'add-files', {
          class: 'button button-primary',
          disabled: false
        }),
        button(copy.exportCombined, 'export', {
          disabled: busy || !report?.overview.source_record_count
        })
      )
    )
  );
  if (error) {
    const notices = {
      analysis_failed: copy.analysisFailed,
      invalid_files: copy.invalidFiles,
      invalid_crunchyroll_file: copy.invalidCrunchyrollFile,
      revision_conflict: copy.revisionConflict,
      request_failed: copy.error_notice,
      import_failed: copy.importFailed
    };
    const text = notices[error];
    root.append(element('p', {class: 'notice', role: 'alert', text}));
    if (error === 'analysis_failed')
      root.append(button(copy.retry, 'retry-analysis'));
  }
  if (!crunchyroll)
    root.append(element('p', {
      class: 'notice',
      role: 'alert',
      text: copy.crunchyrollUnavailable
    }));
  const failed =
    prime?.building_generation?.state === 'failed' ||
    Boolean(
      netflix?.latest_failed_generation &&
        netflix.latest_failed_generation.source_generation_id ===
          netflix?.active_generation?.id
    );
  if (failed && !error)
    root.append(
      element('p', {
        class: 'notice',
        role: 'alert',
        text: copy.analysisFailed
      }),
      button(copy.retry, 'retry-analysis')
    );
  if (uploadOpen || !activeProviders.length)
    root.append(renderUpload(copy, activeProviders.length > 0));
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
      if (snapshot?.building_generation && !uploadTransfer)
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
  if (activeProviders.length) {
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
    root.append(renderFilters(copy));
  }
  if (report && activeProviders.length) {
    const tabs = element('nav', {
      class: 'workspace-tabs',
      role: 'tablist',
      'aria-label': copy.heading
    });
    for (const name of VIEWS)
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
          text: name === 'overview' ? copy.overview : copy.history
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
    } else renderHistory(panel, copy);
    root.append(panel, renderAbout(copy));
  }
  root.addEventListener('click', (event) => {
    const target = /** @type {Element} */ (event.target);
    const tab = target.closest('[data-media-view]');
    if (tab) {
      view = tab.getAttribute('data-media-view');
      if (view !== 'history') clearExpandedTitles();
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
    if ([MEDIA_FILE_INPUT, CRUNCHYROLL_FILE_INPUT].includes(target.id) && target.files?.length) {
      const files = Array.from(target.files);
      const expectedProvider = target.id === CRUNCHYROLL_FILE_INPUT ? CRUNCHYROLL_PROVIDER : '';
      void uploadFiles(files, expectedProvider).catch(showError);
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
function renderUpload(copy, canClose) {
  const files = element('input', {
    id: MEDIA_FILE_INPUT,
    type: 'file',
    accept: '.csv,.zip,text/csv,application/zip',
    multiple: true,
    disabled: busy
  });
  const crunchyrollFile = element('input', {
    id: CRUNCHYROLL_FILE_INPUT,
    type: 'file',
    accept: '.csv,text/csv',
    hidden: true,
    disabled: busy
  });
  const crunchyrollImport = element('button', {
    type: 'button',
    class: 'button',
    disabled: busy,
    'data-media-import': CRUNCHYROLL_PROVIDER,
    text: `${providerName(CRUNCHYROLL_PROVIDER)} CSV`
  });
  crunchyrollImport.addEventListener('click', () => crunchyrollFile.click());
  return element(
    'section',
    {class: 'panel media-upload', 'aria-label': copy.uploadTitle},
    element(
      'div',
      {class: 'media-upload-heading'},
      element('h2', {text: copy.uploadTitle}),
      element(
        'div',
        {class: 'page-heading-actions'},
        crunchyrollImport,
        canClose
          ? button(copy.close, 'close-upload', {class: 'button button-quiet'})
          : null
      )
    ),
    field(copy.uploadHint, MEDIA_FILE_INPUT, files),
    crunchyrollFile,
    element(
      'div',
      {class: 'media-guides'},
      element('a', {href: '#guide/netflix', text: copy.netflixGuide}),
      element('a', {href: '#guide/amazon', text: copy.primeGuide})
    )
  );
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
    ['netflix', 'Netflix'],
    ['prime-video', 'Prime Video'],
    ['crunchyroll', 'Crunchyroll']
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
    const page = await getMediaReport({...currentReport.filter, title_id: titleID}, request.signal, entries.next);
    if (request.signal.aborted) return;
    if (page.revision !== currentReport.revision) {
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
                [copy.sourceFormat, record.source.format],
                [copy.sourceLink, element('a', {
                  href: record.source.url,
                  target: '_blank',
                  rel: 'noreferrer',
                  text: 'Crunchyroll'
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
        button(copy.replaceFile, 'add-files'),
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
async function uploadFiles(files, expectedProvider) {
  if (busy || !enabled) return;
  busy = true;
  error = '';
  uploadOpen = false;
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
    const providers = await Promise.all(files.map(importProvider));
    if (transfer.signal.aborted) return;
    const valid = expectedProvider
      ? providers.length === 1 && providers[0] === expectedProvider
      : !providers.includes('invalid') && new Set(providers).size === providers.length;
    if (!valid) {
      error = expectedProvider ? 'invalid_crunchyroll_file' : 'invalid_files';
      uploadOpen = true;
      return;
    }
    refreshNeeded = true;
    for (let index = 0; index < files.length; index++) {
      if (transfer.signal.aborted) return;
      const provider = providers[index];
      suspended.delete(provider);
      if (provider === 'netflix') {
        const generation = await createLocalGeneration(request.signal);
        cancelPending = () => cancelGeneration(generation.id, request.signal);
        if (transfer.signal.aborted) return;
        netflix = {...netflix, building_generation: generation};
        redraw();
        await uploadViewingActivity(
          generation.id,
          files[index],
          transfer.signal
        );
      } else if (provider === 'prime-video') {
        const generation = await createPrimeGeneration(request.signal);
        cancelPending = () => cancelPrimeGeneration(generation.id, request.signal);
        if (transfer.signal.aborted) return;
        prime = {...prime, building_generation: generation};
        redraw();
        await uploadPrimeArchive(generation.id, files[index], transfer.signal);
      } else {
        const current =
          crunchyroll || await getCrunchyrollProvider(transfer.signal);
        if (transfer.signal.aborted) return;
        const imported = await uploadCrunchyrollHistory(
          files[index],
          current.revision,
          transfer.signal
        );
        if (transfer.signal.aborted) return;
        if (crunchyroll?.revision !== imported.revision) resetPagination();
        crunchyroll = imported;
      }
      if (transfer.signal.aborted) return;
      cancelPending = null;
    }
  } catch (failure) {
    if (transfer.signal.aborted || failure.name === 'AbortError') return;
    error = failure.status === 412 ? 'revision_conflict' : 'import_failed';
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
/** @param {File} file @returns {Promise<string>} */
async function importProvider(file) {
  if (file.name.toLowerCase().endsWith('.zip')) return 'prime-video';
  if (!file.name.toLowerCase().endsWith('.csv')) return 'invalid';
  const text = await file.slice(0, 4096).text();
  const header = text.replace(/^\uFEFF/, '').split(/[\r\n]/)
    .find((line) => line.trim() !== '') || '';
  const fields = header.split(',').map((field) =>
    /^"[^"]*"$/.test(field) ? field.slice(1, -1) : field
  );
  if (fields.length === CRUNCHYROLL_HEADER.length &&
    fields.every((field, index) => field === CRUNCHYROLL_HEADER[index])
  ) return 'crunchyroll';
  if (fields.some((field) => /crunchyroll|history_date|series_or_collection/.test(field))) return 'invalid';
  return fields.includes('Title') && fields.includes('Date') ? 'netflix' : 'invalid';
}
async function perform(action, copy) {
  if (action === 'cancel-upload') {
    if (uploadTransfer) {
      uploadTransfer.abort();
      redraw();
    }
    return;
  }
  if (action === 'add-files') {
    uploadOpen = true;
    redraw();
    document.getElementById(MEDIA_FILE_INPUT)?.focus();
    return;
  }
  if (action === 'close-upload') {
    uploadOpen = false;
    redraw();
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
  const provider = action.endsWith('crunchyroll')
    ? 'crunchyroll'
    : action.endsWith('netflix')
      ? 'netflix'
      : 'prime-video';
  const deletionRevision = crunchyroll?.revision;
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
      else await deleteCrunchyrollProvider(deletionRevision, request.signal);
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
