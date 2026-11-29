// @ts-check

export const WORKSPACE_PROVIDER_IDS = Object.freeze(['netflix', 'openai']);
export const VIEWING_HISTORY_ROUTE = 'viewing-history';
export const CRUNCHYROLL_PROVIDER = 'crunchyroll';
export const CRUNCHYROLL_IMPORT_HASH = `#app/${VIEWING_HISTORY_ROUTE}?import=${CRUNCHYROLL_PROVIDER}`;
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
 *   {name: 'viewing-history', importProvider?: 'crunchyroll'} |
 *   {name: 'openai'} |
 *   {name: 'credits'}} Route
 */

export function catalogHash(section) {
  return `#catalog?section=${section}`;
}

export function guideTopicHash(guideHash, topic) {
  return `${guideHash}?topic=${topic}`;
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
    return {
      name: VIEWING_HISTORY_ROUTE,
      importProvider: routeParameter(parameters, 'import') === CRUNCHYROLL_PROVIDER
        ? CRUNCHYROLL_PROVIDER
        : undefined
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
