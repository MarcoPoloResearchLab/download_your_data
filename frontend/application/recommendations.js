// @ts-check
import {
  APIError,
  RATING_VALUES,
  changeRating,
  findRecommendations,
  getRatingState,
  searchCatalog
} from './api.js';
import {element} from './dom.js';

/** @typedef {import('./api.js').Rating} Rating */
/** @typedef {import('./api.js').CatalogTitle} CatalogTitle */
/** @typedef {import('./api.js').RatingState} RatingState */
/** @typedef {import('./api.js').Recommendations} Recommendations */
/** @typedef {typeof import('./media-copy.js').MEDIA_COPY.en.discovery} Labels */

const control = (text, action, attributes = {}) => {
  const button = element('button', {type: 'button', class: 'button', text, ...attributes});
  button.addEventListener('click', action);
  return button;
};
/** @param {CatalogTitle} work */
const key = (work) => work.id + '-' + work.season;

/** One instance per authenticated workspace. Nothing is written to browser storage. */
export class RecommendationView {
  /** @type {RatingState|null} */
  state = null;
  /** @type {Rating[]} */
  edits = [];
  /** @type {Recommendations|null} */
  results = null;
  /** @type {(CatalogTitle & {year:string})[]|null} */
  matches = null;
  /** @type {AbortController|null} */
  reading = null;
  /** @type {AbortController|null} */
  ranking = null;
  /** @type {AbortController|null} */
  searching = null;
  lifetime = new AbortController();
  writing = false;
  active = false;
  optedIn = false;
  query = '';
  seasons = new Map();
  failure = '';
  saved = false;
  language = '';
  dateFilter = 'dates';
  profile = '';
  redraw = () => {};
  timer = 0;

  close() {
    this.active = false;
    this.reading?.abort();
    this.reading = null;
    this.searching?.abort();
    this.searching = null;
    this.stopRanking();
    this.optedIn = false;
  }
  dispose() {
    this.close();
    this.lifetime.abort();
  }
  stopRanking() {
    window.clearTimeout(this.timer);
    this.ranking?.abort();
    this.ranking = null;
    this.results = null;
  }
  async refresh() {
    if (!this.active || this.writing) return;
    this.stopRanking();
    this.reading?.abort();
    const request = new AbortController();
    this.reading = request;
    try {
      const current = await getRatingState(request.signal);
      if (request.signal.aborted) return;
      this.state = current;
      if (!this.edits.length) this.failure = '';
      this.scheduleRanking();
    } catch {
      if (!request.signal.aborted && !this.edits.length) this.failure = 'failure';
    } finally {
      if (!request.signal.aborted) {
        this.reading = null;
        this.redraw();
      }
    }
  }
  scheduleRanking() {
    this.stopRanking();
    if (!this.active || !this.optedIn || this.edits.length || !this.state?.configured) return;
    if (!this.hasPositive()) {
      this.optedIn = false;
      return;
    }
    const revision = this.state.revision;
    const request = new AbortController();
    this.ranking = request;
    this.timer = window.setTimeout(async () => {
      try {
        const results = await findRecommendations(revision, this.language, request.signal);
        if (!request.signal.aborted) this.results = results;
      } catch (error) {
        if (request.signal.aborted) return;
        if (error instanceof APIError && error.status === 409) {
          void this.refresh();
          return;
        }
        this.failure = 'failure';
        this.optedIn = false;
      } finally {
        if (!request.signal.aborted) {
          this.ranking = null;
          this.redraw();
        }
      }
    }, 400);
  }
  hasPositive() {
    return this.state?.ratings
      .filter((item) => ['loved', 'liked', 'disliked'].includes(item.value))
      .slice(0, 15)
      .some((item) => item.value !== 'disliked');
  }
  /** @param {Rating} edit */
  edit(edit) {
    this.edits.push(edit);
    this.stopRanking();
    this.saved = false;
    this.reading?.abort();
    this.reading = null;
    void this.persist();
  }
  async persist() {
    if (this.writing || !this.state) return;
    this.writing = true;
    this.failure = '';
    this.redraw();
    const signal = this.lifetime.signal;
    try {
      while (this.edits.length) {
        const saved = await changeRating(this.edits[0], this.state.revision, signal);
        if (signal.aborted) return;
        this.state = {...this.state, ...saved};
        this.edits.shift();
      }
      this.saved = true;
    } catch (error) {
      if (signal.aborted) return;
      this.failure = error instanceof APIError && error.status === 409 ? 'conflict' : 'unsaved';
    } finally {
      this.writing = false;
      if (this.active && !signal.aborted) {
        this.redraw();
        void this.refresh();
      }
    }
  }
  async lookup() {
    this.searching?.abort();
    if (!this.query.trim()) return;
    const request = new AbortController();
    this.searching = request;
    this.matches = null;
    this.failure = '';
    this.redraw();
    try {
      const matches = await searchCatalog(this.query.trim(), this.language, request.signal);
      if (!request.signal.aborted) this.matches = matches;
    } catch {
      if (!request.signal.aborted) this.failure = 'failure';
    } finally {
      if (!request.signal.aborted) {
        this.searching = null;
        this.redraw();
      }
    }
  }

  /** @param {Labels} copy */
  render(copy, language, redraw, providerName) {
    this.redraw = redraw;
    if (!this.active || this.language !== language) {
      this.active = true;
      this.language = language;
      this.matches = null;
      this.searching?.abort();
      this.searching = null;
      void this.refresh();
    }
    const section = element('section', {class: 'media-discovery'});
    const state = this.state;
    const busy = this.writing || this.reading || this.ranking || this.searching;
    const notice = this.failure
      ? copy[this.failure]
      : busy
        ? copy.pending
        : this.saved
          ? copy.saved
          : '';
    section.append(
      element('p', {text: copy.intro}),
      element('small', {text: copy.privacy}),
      element('p', {class: 'rating-status', role: this.failure ? 'alert' : 'status', text: notice})
    );
    if (!state) return section;
    const blocked = this.edits.length && !this.writing;
    const ratings = new Map(state.ratings.map((item) => [key(item), item]));
    for (const edit of this.edits) ratings.set(key(edit), edit);
    /** @param {CatalogTitle} work */
    const label = (work) =>
      work.title + (work.season ? ' · ' + copy.season + ' ' + work.season : '');
    if (blocked) {
      const pending = this.edits[0];
      const current = state.ratings.find((item) => key(item) === key(pending));
      section.append(
        element(
          'div',
          {class: 'rating-conflict'},
          element('strong', {
            text:
              label(pending) +
              ' · ' +
              (current ? copy[current.value] + ' → ' : '') +
              copy[pending.value]
          }),
          control(copy.keep, () => void this.persist(), {disabled: this.reading}),
          control(
            copy.discard,
            () => {
              this.edits.shift();
              void this.persist();
            },
            {disabled: this.reading}
          )
        )
      );
    }
    /** @param {CatalogTitle} work */
    const selector = (work, area) => {
      const rated = ratings.get(key(work));
      const options = rated ? [...RATING_VALUES, 'remove'] : RATING_VALUES;
      const select = element(
        'select',
        {
          id: 'rating-' + area + '-' + key(work),
          'data-media-history-focus': '',
          'data-rating-id': work.id,
          'aria-label': copy.rate + ' · ' + label(work),
          disabled: blocked
        },
        element('option', {text: copy.rate, value: '', disabled: true, selected: !rated}),
        ...options.map((value) =>
          element('option', {text: copy[value], value, selected: rated?.value === value})
        )
      );
      select.addEventListener('change', () => {
        const season = area === 'search' ? this.seasons.get(work.id) || 0 : work.season;
        if (area === 'search') {
          this.matches = null;
          this.query = '';
          this.seasons.clear();
        }
        this.edit({id: work.id, season, title: work.title, value: select.value});
      });
      return select;
    };
    const titleRow = (work, area, detail) =>
      element(
        'li',
        {class: 'rating-row'},
        element(
          'div',
          {},
          element('strong', {text: label(work)}),
          element('small', {text: detail})
        ),
        selector(work, area)
      );
    const kind = (work) => (work.id.startsWith('tmdb:series:') ? copy.series : copy.movie);
    if (state.configured) {
      const search = element('input', {
        type: 'search',
        id: 'discovery-search',
        value: this.query,
        placeholder: copy.lookup,
        'aria-label': copy.lookup,
        required: '',
        maxlength: 180,
        autocomplete: 'off'
      });
      search.addEventListener('input', () => {
        this.query = search.value;
        this.seasons.clear();
        if (this.matches || this.searching) {
          this.searching?.abort();
          this.searching = null;
          this.matches = null;
          this.redraw();
        }
      });
      const form = element(
        'form',
        {class: 'rating-search', role: 'search'},
        search,
        element('button', {type: 'submit', class: 'button', text: copy.search, disabled: blocked})
      );
      form.addEventListener('submit', (event) => {
        event.preventDefault();
        if (!blocked) void this.lookup();
      });
      section.append(form);
      const matchRow = (work) => {
        const row = titleRow(
          work,
          'search',
          [kind(work), work.year, 'TMDB ' + work.id.split(':')[2]].filter(Boolean).join(' · ')
        );
        if (work.id.startsWith('tmdb:series:')) {
          const season = element('input', {
            type: 'number',
            min: 1,
            max: 999,
            step: 1,
            placeholder: copy.season,
            id: 'season-' + work.id,
            'data-season-id': work.id,
            value: this.seasons.get(work.id) || '',
            'aria-label': copy.season + ' · ' + work.title
          });
          season.addEventListener('input', () => {
            if (season.validity.valid) this.seasons.set(work.id, Number(season.value));
            row.querySelector('select').disabled = !season.validity.valid || Boolean(blocked);
          });
          row.firstElementChild.append(season);
        }
        return row;
      };
      if (this.matches)
        section.append(
          this.matches.length
            ? element('ul', {}, ...this.matches.map(matchRow))
            : element('p', {text: copy.missing})
        );
      section.append(
        element('small', {text: copy.limit}),
        control(
          this.optedIn ? copy.stop : copy.find,
          () => {
            this.optedIn = !this.optedIn;
            this.failure = '';
            this.scheduleRanking();
            this.redraw();
          },
          {
            class: 'button button-primary',
            'data-find-picks': '',
            disabled: blocked || this.writing || this.reading || !this.hasPositive()
          }
        )
      );
    } else section.append(element('p', {text: copy.unavailable}));
    const filter = (id, items, value, change) => {
      const select = element(
        'select',
        {id, 'data-media-history-focus': '', 'aria-label': items[0][1]},
        ...items.map(([option, text]) =>
          element('option', {text, value: option, selected: value === option})
        )
      );
      select.addEventListener('change', () => {
        change(select.value);
        this.redraw();
      });
      return select;
    };
    if (this.results) {
      const {picks, works, people, missing, as_of: date} = this.results;
      const format = new Intl.NumberFormat(language, {
        signDisplay: 'always',
        maximumFractionDigits: 2
      });
      section.append(
        element('h2', {text: copy.picks}),
        element('small', {
          text: [copy.coverage + ' ' + works, copy.people + ' ' + people, 'TMDB ' + date].join(
            ' · '
          )
        })
      );
      if (missing.length)
        section.append(
          element('small', {text: copy.noCredits + ' · ' + missing.map(label).join(', ')})
        );
      if (picks.length)
        section.append(
          filter(
            'discovery-dates',
            [
              ['dates', copy.dates],
              ['released', copy.released],
              ['upcoming', copy.upcoming],
              ['unknown', copy.undated]
            ],
            this.dateFilter,
            (value) => {
              this.dateFilter = value;
            }
          )
        );
      const visible = picks.filter(
        (pick) =>
          this.dateFilter === 'dates' ||
          this.dateFilter === (!pick.date ? 'unknown' : pick.date > date ? 'upcoming' : 'released')
      );
      if (!visible.length)
        section.append(
          element('p', {'data-picks-empty': '', text: picks.length ? copy.noDates : copy.empty})
        );
      for (const pick of visible) {
        const article = element(
          'article',
          {'data-pick-id': pick.id},
          element(
            'header',
            {class: 'rating-row'},
            element(
              'div',
              {},
              element('h3', {text: pick.title}),
              element('small', {
                text: [kind(pick), pick.date || copy.undated, format.format(pick.score)].join(' · ')
              })
            ),
            selector(pick, 'pick')
          )
        );
        article.append(
          element(
            'ul',
            {},
            ...pick.reasons.map((reason) =>
              element(
                'li',
                {},
                element(
                  'strong',
                  {},
                  format.format(reason.contribution) + ' · ',
                  element('a', {
                    href: 'https://www.themoviedb.org/person/' + reason.person_id,
                    rel: 'noreferrer',
                    target: '_blank',
                    text: reason.person
                  }),
                  ' · ' + copy[reason.role] + ' (' + reason.job + ')'
                ),
                element('small', {
                  text: reason.sources
                    .map(
                      (source) =>
                        label(source) + ' (' + copy[source.value] + ' · ' + source.job + ')'
                    )
                    .join(', ')
                })
              )
            )
          )
        );
        section.append(article);
      }
    }
    const source = (item) =>
      [providerName(item.provider), item.profile].filter(Boolean).join(' · ');
    const profiles = [...new Set(state.suggestions.map(source))];
    if (!profiles.includes(this.profile)) this.profile = '';
    const suggestions = new Map();
    for (const item of state.suggestions) {
      if (this.profile && this.profile !== source(item)) continue;
      if (!ratings.has(key(item)) && !suggestions.has(key(item))) suggestions.set(key(item), item);
      if (suggestions.size === 15) break;
    }
    if (suggestions.size)
      section.append(
        element('h2', {text: copy.history}),
        profiles.length > 1
          ? filter(
              'discovery-profile',
              [['', copy.profiles], ...profiles.map((name) => [name, name])],
              this.profile,
              (value) => {
                this.profile = value;
              }
            )
          : null,
        element(
          'ul',
          {},
          ...Array.from(suggestions.values(), (item) => titleRow(item, 'history', source(item)))
        )
      );
    if (ratings.size)
      section.append(
        element('h2', {text: copy.ratings}),
        element(
          'ul',
          {},
          ...Array.from(ratings.values(), (item) => titleRow(item, 'rated', kind(item)))
        )
      );
    return section;
  }
}
