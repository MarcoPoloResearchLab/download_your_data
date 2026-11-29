// @ts-check

export const WORKSPACE_PROVIDER_IDS = Object.freeze(['netflix', 'openai']);
export const VIEWING_HISTORY_ROUTE = 'viewing-history';
export const CRUNCHYROLL_PROVIDER = 'crunchyroll';
/** @typedef {'netflix'|'prime-video'|'crunchyroll'|'youtube'} MediaImportProvider */
export const MEDIA_IMPORT_PROVIDERS = Object.freeze(['netflix', 'prime-video', CRUNCHYROLL_PROVIDER, 'youtube']);
export const MEDIA_IMPORT_GUIDES = Object.freeze({
  netflix: {provider: 'netflix', entry: 'netflix-viewing'},
  'prime-video': {provider: 'amazon', topic: 'prime-video', entry: 'prime-video-viewing'},
  crunchyroll: {provider: CRUNCHYROLL_PROVIDER, entry: 'crunchyroll-profile'},
  youtube: {provider: 'youtube', entry: 'youtube-history'}
});
const WORKSPACE_ROUTE_IDS = Object.freeze(['openai', VIEWING_HISTORY_ROUTE]);
export const GUIDE_ONLY_PROVIDER_IDS = Object.freeze([
  'facebook',
  'instagram',
  'whatsapp',
  'threads',
  'linkedin',
  'tiktok',
  'x',
  'youtube',
  'google',
  'amazon'
]);

/**
 * @typedef {{name: 'catalog', section?: string} |
 *   {name: 'guide', provider: string, topic?: string} |
 *   {name: 'viewing-history', importProvider?: MediaImportProvider} |
 *   {name: 'openai'} |
 *   {name: 'credits'}} Route
 */

export function catalogHash(section) {
  return `#catalog?section=${section}`;
}

export function guideTopicHash(guideHash, topic) {
  return `${guideHash}?topic=${topic}`;
}

export function mediaImportHash(provider) {
  return `#app/${VIEWING_HISTORY_ROUTE}?import=${provider}`;
}

function routeParameter(parameters, name) {
  const values = parameters.getAll(name);
  return values.length === 1 && /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(values[0])
    ? values[0]
    : undefined;
}

/** @returns {Route} */
export function parseRoute() {
  const raw = window.location.hash.replace(/^#/, '');
  const queryStart = raw.indexOf('?');
  const path = queryStart === -1 ? raw : raw.slice(0, queryStart);
  const parameters = new URLSearchParams(queryStart === -1 ? '' : raw.slice(queryStart + 1));
  if (path === `app/${VIEWING_HISTORY_ROUTE}`) {
    const importProvider = /** @type {MediaImportProvider|undefined} */ (routeParameter(parameters, 'import'));
    return {
      name: VIEWING_HISTORY_ROUTE,
      importProvider: MEDIA_IMPORT_PROVIDERS.includes(importProvider) ? importProvider : undefined
    };
  }
  if (path === 'app/openai') {
    return {name: 'openai'};
  }
  if (path === 'credits') {
    return {name: 'credits'};
  }
  if (path.startsWith('guide/')) {
    const provider = path.slice('guide/'.length);
    if (
      WORKSPACE_PROVIDER_IDS.includes(provider) ||
      GUIDE_ONLY_PROVIDER_IDS.includes(provider) ||
      provider === CRUNCHYROLL_PROVIDER
    ) {
      return {name: 'guide', provider, topic: routeParameter(parameters, 'topic')};
    }
  }
  return {
    name: 'catalog',
    section: path === 'catalog' ? routeParameter(parameters, 'section') : undefined
  };
}

export function navigate(route, provider = '') {
  if (WORKSPACE_ROUTE_IDS.includes(route)) {
    window.location.hash = `app/${route}`;
  } else if (route === 'guide') {
    window.location.hash = `guide/${provider}`;
  } else if (route === 'credits') {
    window.location.hash = 'credits';
  } else {
    window.location.hash = 'catalog';
  }
}

export function isWorkspaceRoute(route) {
  return WORKSPACE_ROUTE_IDS.includes(route.name);
}
