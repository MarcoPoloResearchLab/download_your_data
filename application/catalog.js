// @ts-check

import {MEDIA_IMPORT_PROVIDERS, VIEWING_HISTORY_ROUTE, mediaImportHash} from './routing.js';

const SECTION_ORDER = [
  'viewing-history',
  'social-activity',
  'orders-purchases',
  'conversations',
  'account-data-tools'
];
const COPY_KEYS = [
  'heading', 'search_label', 'categories_label', 'no_results',
  'format_help', 'csv_header', 'csv_details'
];

export const CATALOG_ACTION_HASHES = Object.freeze({
  [VIEWING_HISTORY_ROUTE]: `#app/${VIEWING_HISTORY_ROUTE}`,
  openai: '#app/openai',
  ...Object.fromEntries(MEDIA_IMPORT_PROVIDERS.map((provider) => [`${provider}-import`, mediaImportHash(provider)]))
});

function isSlug(value) {
  return typeof value === 'string' && /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(value);
}

function isCopy(value) {
  return typeof value === 'string' && value.trim().length > 0;
}

function hasExactKeys(record, keys) {
  return Boolean(
    record && typeof record === 'object' && !Array.isArray(record) &&
    Object.keys(record).length === keys.length &&
    keys.every((key) => Object.hasOwn(record, key))
  );
}

function entryAction(entry) {
  if (entry.provider === 'openai') return 'openai';
  if (entry.provider === 'amazon' && entry.topic?.id === 'prime-video') return 'prime-video-import';
  if (MEDIA_IMPORT_PROVIDERS.includes(entry.provider)) return `${entry.provider}-import`;
  return undefined;
}

export function validateCatalog(catalog, providerIDs, strings, locales) {
  if (
    !hasExactKeys(catalog, ['sections', 'entries']) ||
    !Array.isArray(catalog.sections) ||
    catalog.sections.length !== SECTION_ORDER.length ||
    SECTION_ORDER.some((section, index) => catalog.sections[index] !== section) ||
    !Array.isArray(catalog.entries)
  ) {
    throw new Error('catalog must contain the five ordered sections and task entries');
  }

  const entryIDs = new Set();
  const foundProviders = new Set();
  const foundSections = new Set();
  const topicKeys = new Set();
  for (const entry of catalog.entries) {
    const keys = ['id', 'provider', 'section',
      ...(entry?.topic !== undefined ? ['topic'] : []),
      ...(entry?.action !== undefined ? ['action'] : [])];
    if (
      !hasExactKeys(entry, keys) || !isSlug(entry.id) || entryIDs.has(entry.id) ||
      !providerIDs.includes(entry.provider) || !SECTION_ORDER.includes(entry.section)
    ) {
      throw new Error('catalog has an invalid or duplicate task entry');
    }
    if (entry.topic !== undefined) {
      const topic = entry.topic;
      if (
        !hasExactKeys(topic, ['id', 'step_id']) ||
        !isSlug(topic.id) || !isSlug(topic.step_id) ||
        topicKeys.has(`${entry.provider}/${topic.id}`)
      ) {
        throw new Error(`catalog entry ${entry.id} has an invalid or duplicate guide topic`);
      }
      topicKeys.add(`${entry.provider}/${topic.id}`);
    }
    if (entry.action !== entryAction(entry)) {
      throw new Error(`catalog entry ${entry.id} has an invalid private action`);
    }
    entryIDs.add(entry.id);
    foundProviders.add(entry.provider);
    foundSections.add(entry.section);
  }
  if (foundProviders.size !== providerIDs.length || foundSections.size !== SECTION_ORDER.length) {
    throw new Error('catalog must cover every provider and section');
  }

  for (const locale of locales) {
    const copy = strings[locale].catalog;
    if (
      !hasExactKeys(copy, [...COPY_KEYS, 'section_names', 'entries']) ||
      COPY_KEYS.some((key) => !isCopy(copy[key])) ||
      !hasExactKeys(copy.section_names, SECTION_ORDER) ||
      SECTION_ORDER.some((section) => !isCopy(copy.section_names[section])) ||
      !hasExactKeys(copy.entries, [...entryIDs])
    ) {
      throw new Error(`catalog copy is incomplete for ${locale}`);
    }

    const providers = new Map(strings[locale].platforms.map((provider) => [provider.id, provider]));
    for (const entry of catalog.entries) {
      const labels = copy.entries[entry.id];
      const keys = [
        'label', 'keywords',
        ...(labels?.service !== undefined ? ['service'] : []),
        ...(entry.topic ? ['topic_hint'] : [])
      ];
      if (
        !hasExactKeys(labels, keys) || !isCopy(labels.label) ||
        (labels.service !== undefined && !isCopy(labels.service)) ||
        !Array.isArray(labels.keywords) || !labels.keywords.length ||
        labels.keywords.some((word) => !isCopy(word)) ||
        (entry.topic && !isCopy(labels.topic_hint))
      ) {
        throw new Error(`catalog entry ${entry.id} has invalid copy for ${locale}`);
      }
      if (entry.topic) {
        const provider = providers.get(entry.provider);
        if (provider.steps.filter((step) => step.id === entry.topic.step_id).length !== 1) {
          throw new Error(`catalog entry ${entry.id} does not identify one guide step for ${locale}`);
        }
      }
    }
  }
}

function normalizeSearch(value) {
  return value.normalize('NFKD')
    .toLowerCase()
    .replace(/\p{M}/gu, '')
    .replace(/[^\p{L}\p{N}]+/gu, ' ')
    .trim();
}

/** @param {string} query */
export function catalogQueryWords(query) {
  return normalizeSearch(query).split(' ').filter(Boolean);
}

/**
 * @param {string[]} words
 * @param {string[]} labels
 */
export function matchesCatalogSearch(words, labels) {
  if (!words.length) return true;
  const index = normalizeSearch(labels.join(' ')).split(' ');
  return words.every((word) => index.some((term) => term.startsWith(word)));
}
