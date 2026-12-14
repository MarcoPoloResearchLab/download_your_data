async page => {
  const baseURL = '__BASE_URL__';
  const validCSV = '__VALID_CSV__';
  const sessionCookie = '__SESSION_COOKIE__';
  const sessionToken = '__SESSION_TOKEN__';
  const loopAwareSiteID = '5a6e13d5-7584-451e-b058-36b9ecef8e8d';
  const loopAwarePixelURL =
    `https://loopaware.mprlab.com/pixel.js?site_id=${loopAwareSiteID}`;
  const loopAwareVisitURLPrefix =
    `https://loopaware-api.mprlab.com/public/visits?site_id=${loopAwareSiteID}&`;
  const browserErrors = [];
  const requestURLs = [];

  page.on('console', (message) => {
    if (message.type() === 'error') {
      browserErrors.push(`console: ${message.text()}`);
    }
  });
  page.on('pageerror', (error) => browserErrors.push(`pageerror: ${error.message}`));
  page.on('request', (request) => requestURLs.push(request.url()));

  const assert = (condition, message) => {
    if (!condition) {
      throw new Error(message);
    }
  };
  const requestedAsset = (assetURL) =>
    requestURLs.some(
      (rawURL) => rawURL === assetURL || rawURL.startsWith(`${assetURL}?`)
    );
  const isCurrentLoopAwareRequest = (rawURL) =>
    rawURL === loopAwarePixelURL || rawURL.startsWith(loopAwareVisitURLPrefix);
  const route = async (hash, readySelector) => {
    await page.evaluate((nextHash) => {
      window.location.hash = nextHash;
    }, hash);
    await page.locator(readySelector).waitFor();
  };
  const protectedRequests = () =>
    requestURLs.filter(
      (rawURL) =>
        rawURL.startsWith(`${baseURL}/api/`) &&
        rawURL !== `${baseURL}/api/health`
    );
  const assertNoHorizontalOverflow = async (label) => {
    const dimensions = await page.evaluate(() => ({
      viewport: window.innerWidth,
      document: document.documentElement.scrollWidth,
      overflow: Array.from(document.querySelectorAll('body *')).filter(node => node.getBoundingClientRect().right > innerWidth && getComputedStyle(node).visibility !== 'hidden').slice(0,8).map(node=>({tag:node.tagName,classes:node.className,right:node.getBoundingClientRect().right}))
    }));
    assert(
      dimensions.document <= dimensions.viewport,
      `${label} overflows horizontally: ${JSON.stringify(dimensions)}`
    );
  };
  const assertInstructionImages = async (providerID) => {
    const screenshotIDs = await page
      .locator(`#${providerID} .instruction-screenshot`)
      .evaluateAll((images) => [
        ...new Set(images.map((image) => image.getAttribute('data-screenshot-id')))
      ]);
    for (const screenshotID of screenshotIDs) {
      const screenshot = page
        .locator(`#${providerID} .instruction-screenshot[data-screenshot-id="${screenshotID}"]`)
        .first();
      await screenshot.scrollIntoViewIfNeeded();
      const pixels = await screenshot.evaluate(async (image) => {
        await image.decode();
        const canvas = document.createElement('canvas');
        canvas.width = 64;
        canvas.height = 64;
        const context = canvas.getContext('2d', {willReadFrequently: true});
        if (!context) {
          throw new Error('instruction screenshot canvas context is unavailable');
        }
        context.drawImage(image, 0, 0, canvas.width, canvas.height);
        const rgba = context.getImageData(0, 0, canvas.width, canvas.height).data;
        const colors = new Map();
        let dominantPixels = 0;
        for (let offset = 0; offset < rgba.length; offset += 4) {
          const color =
            ((rgba[offset] >> 4) << 8) |
            ((rgba[offset + 1] >> 4) << 4) |
            (rgba[offset + 2] >> 4);
          const count = (colors.get(color) || 0) + 1;
          colors.set(color, count);
          dominantPixels = Math.max(dominantPixels, count);
        }
        return {
          naturalWidth: image.naturalWidth,
          naturalHeight: image.naturalHeight,
          distinctColors: colors.size,
          dominantPixels,
          totalPixels: canvas.width * canvas.height
        };
      });
      assert(
        pixels.naturalWidth > 0 &&
          pixels.naturalHeight > 0 &&
          pixels.distinctColors >= 8 &&
          pixels.dominantPixels * 1000 <= pixels.totalPixels * 995,
        `${providerID} screenshot ${screenshotID} lacks decoded visible content: ${JSON.stringify(pixels)}`
      );
    }
  };
  const snapshot = async () =>
    page.evaluate(async () => {
      const response = await fetch('/api/providers/netflix', {
        cache: 'no-store',
        credentials: 'include'
      });
      if (!response.ok) {
        throw new Error(`snapshot HTTP ${response.status}`);
      }
      return response.json();
    });
  const waitForSnapshot = async (predicate, label) => {
    const deadline = Date.now() + 15000;
    while (Date.now() < deadline) {
      const value = await snapshot();
      if (predicate(value)) {
        return value;
      }
      await page.waitForTimeout(50);
    }
    throw new Error(`timed out waiting for ${label}`);
  };
  const setSharedAuth = async (authenticated) => {
    await page.evaluate((nextAuthenticated) => {
      const header = document.querySelector('#app-header');
      if (
        !window.MPRUI ||
        !window.MPRUI.testing ||
        typeof window.MPRUI.testing.authenticate !== 'function' ||
        typeof window.MPRUI.testing.unauthenticate !== 'function'
      ) {
        throw new Error('mpr-ui browser test lifecycle is unavailable');
      }
      if (nextAuthenticated) {
        window.MPRUI.testing.authenticate(header, {
          user_id: 'browser-smoke-user',
          user_email: 'browser-contract@example.invalid',
          user_display_name: 'Browser Contract',
          user_avatar_url: 'https://lh3.googleusercontent.com/a/browser-contract',
          display: 'Browser Contract',
          avatar_url: 'https://lh3.googleusercontent.com/a/browser-contract'
        });
      } else {
        window.MPRUI.testing.unauthenticate(header);
      }
    }, authenticated);
  };
  const catalogAnalysisActions = page.locator('.catalog .provider-analysis-action');
  const viewingHistoryShortcut = page.locator(
    '.catalog .page-heading a[href="#app/viewing-history"]'
  );
  const assertAnalysisActionsHidden = async (phase) => {
    assert(
      await catalogAnalysisActions.count() === 0 &&
        await viewingHistoryShortcut.count() === 0,
      `private analysis actions must be absent from the catalog ${phase}`
    );
  };

  const assertAnalysisActionLayout = async () => {
    for (const width of [320, 390, 659, 960, 1440]) {
      await page.setViewportSize({width, height:1000});
      for (const locale of ['en', 'es', 'fr', 'ru']) {
        await page.locator(`[data-language="${locale}"]`).click();
        const cards = await page.locator('.provider-card').evaluateAll((nodes) => nodes.map((card) => {
          const bounds = card.getBoundingClientRect();
          const action = card.querySelector('.provider-analysis-action,.provider-import-action');
          const actionBounds = action?.getBoundingClientRect();
          const titleBounds = card.querySelector('.provider-name').getBoundingClientRect();
          return {
            id:card.getAttribute('data-provider-id'),
            primitive:card.localName,
            layout:card.getAttribute('layout'),
            top:actionBounds ? actionBounds.top - bounds.top : null,
            right:actionBounds ? bounds.right - actionBounds.right : null,
            overlapsTitle:actionBounds ? actionBounds.left < titleBounds.right && actionBounds.right > titleBounds.left && actionBounds.top < titleBounds.bottom && actionBounds.bottom > titleBounds.top : false
          };
        }));
        const analysisCards = cards.filter((card) => card.top !== null);
        assert(analysisCards.map((card) => card.id).sort().join(',') === 'amazon,crunchyroll,netflix,openai,youtube', 'catalog offers imports for the four viewing-history providers and private conversation analysis');
        assert(Math.max(...analysisCards.map((card) => card.top)) - Math.min(...analysisCards.map((card) => card.top)) <= 1, `analysis actions have one top inset at ${width}/${locale}: ${JSON.stringify(analysisCards)}`);
        assert(Math.max(...analysisCards.map((card) => card.right)) - Math.min(...analysisCards.map((card) => card.right)) <= 1, `analysis actions have one right inset at ${width}/${locale}`);
        assert(analysisCards.every((card) => !card.overlapsTitle), `analysis actions do not overlap titles at ${width}/${locale}`);
        assert(cards.every((card) => card.primitive === 'mpr-entity-card' && card.layout === 'tile'), 'provider cards express the shared tile DSL');
        await assertNoHorizontalOverflow(`provider cards ${width}/${locale}`);
      }
    }
    await page.locator('[data-language="en"]').click();
  };

  await page.setViewportSize({width: 1440, height: 1000});
  let releaseConfiguration;
  const configurationGate = new Promise(resolve => {releaseConfiguration = resolve;});
  await page.route(`${baseURL}/config-ui.yaml`, async configuration => {
    await configurationGate;
    await configuration.continue();
  });
  const configurationRequest = page.waitForRequest(request => request.url() === `${baseURL}/config-ui.yaml`);
  await page.goto(baseURL, {waitUntil: 'domcontentloaded'});
  await configurationRequest;
  await page.locator('.catalog').waitFor();
  await assertAnalysisActionsHidden('while shared authentication configuration is pending');
  releaseConfiguration();
  await page.waitForFunction(
    () =>
      customElements.get('mpr-header') &&
      customElements.get('mpr-footer') &&
      window.MPRUI?.testing
  );
  await page.unroute(`${baseURL}/config-ui.yaml`);
  await page.locator('.catalog').waitFor();
  assert(
    await page.locator('.catalog .page-heading h1').textContent() === 'Find your data',
    'catalog heading introduces data discovery'
  );
  await assertAnalysisActionsHidden('while initial shared authentication is pending');
  await setSharedAuth(false);
  await assertAnalysisActionsHidden('when signed out');

  const netflixGuide = page.locator('.provider-card[data-provider-id="netflix"] .provider-import-action');
  await netflixGuide.focus();
  await netflixGuide.press('Enter');
  await page.locator('#netflix').waitFor();
  assert(await page.evaluate(() => location.hash) === '#app/viewing-history?import=netflix', 'platform import keeps keyboard navigation to public instructions');
  for (const [provider, guide] of [['netflix','netflix'],['prime-video','amazon'],['crunchyroll','crunchyroll'],['youtube','youtube']]) {
    await route(`#app/viewing-history?import=${provider}`, `.workspace-gate #${guide}`);
    assert(await page.locator('.workspace-gate h1').count()===1,'platform import has one page heading');
    assert(await page.locator('.workspace-gate input[type="file"]').count()===0,'public import instructions keep upload controls behind sign-in');
    assert(!await page.locator('#header-context').isVisible(),'platform import removes the duplicate header title');
    if(provider==='youtube') {
      const instructions=await page.locator('#youtube').innerText();
      assert(instructions.includes('JSON')&&instructions.includes('ZIP'),'YouTube instructions select the supported export format');
    }
  }
  await route('#catalog', '.catalog');

  assert(
    JSON.stringify((await page.locator('.provider-card[data-entry-id]').evaluateAll(cards => cards.map(card => card.getAttribute('data-entry-id')))).sort()) === JSON.stringify([
      'netflix-viewing', 'prime-video-viewing', 'youtube-history', 'crunchyroll-profile',
      'facebook-posts', 'instagram-activity', 'threads-activity', 'linkedin-activity',
      'tiktok-activity', 'x-posts', 'amazon-orders', 'openai-conversations',
      'whatsapp-chats', 'facebook-messages', 'google-account',
      'google-authenticator-export', 'password-merger', 'whatsapp-account'
    ].sort()),
    'catalog exposes every service and data workflow once'
  );
  assert(
    JSON.stringify(await page.locator('.provider-card[data-provider-id]').evaluateAll(cards => [...new Set(cards.map(card => card.getAttribute('data-provider-id')))].sort())) ===
      JSON.stringify(['netflix','amazon','youtube','crunchyroll','facebook','instagram','threads','linkedin','tiktok','x','openai','whatsapp','google','google-authenticator','apple-passwords'].sort()),
    'catalog keeps every canonical provider and tool reachable'
  );
  const catalogDestinations = await page.locator('.provider-card').evaluateAll(cards => cards.map(card => ({
    entry: card.getAttribute('data-entry-id'),
    provider: card.getAttribute('data-provider-id'),
    href: card.querySelector('.provider-card-guide,.provider-import-action')?.getAttribute('href')
  })));
  assert(
    catalogDestinations.every(({entry,provider,href}) => {
      const imports={'netflix-viewing':'netflix','prime-video-viewing':'prime-video','youtube-history':'youtube','crunchyroll-profile':'crunchyroll'};
      if(imports[entry]) return href===`#app/viewing-history?import=${imports[entry]}`;
      if (provider === 'google-authenticator') return href === '/tools/google-authenticator/';
      if (provider === 'apple-passwords') return href === '/tools/password-merger/';
      return href === `#guide/${provider}` || href?.startsWith(`#guide/${provider}?topic=`);
    }),
    'every catalog entry opens platform import instructions, a guide, or a working tool'
  );
  assert(
    await page.locator('.provider-card[data-provider-id="google-authenticator"] a[href="/tools/google-authenticator/"]').count() === 1,
    'Google Authenticator provider must link to the local browser tool'
  );
  assert(
    await page.locator('.provider-card[data-provider-id="apple-passwords"] a[href="/tools/password-merger/"]').count() === 1,
    'Apple Passwords provider must link to the working password merger'
  );
  assert(
    await page.locator('.catalog .page-heading h1').textContent() ===
      'Find your data' &&
      await page.locator('.catalog .page-heading .lede').count() === 0,
    'catalog starts with the data discovery heading'
  );
  const catalogSearch = page.getByRole('searchbox', {name: 'Search by service or data type', exact: true});
  assert(await catalogSearch.count() === 1, 'catalog exposes one service and data search');
  assert(
    await catalogSearch.evaluate(input => Boolean(input.compareDocumentPosition(document.querySelector('.catalog-categories')) & Node.DOCUMENT_POSITION_FOLLOWING)),
    'catalog search precedes category navigation'
  );
  const categoryIDs = ['viewing-history','social-activity','orders-purchases','conversations','account-data-tools'];
  for (const sectionID of categoryIDs) {
    assert(
      await page.locator(`.catalog-categories a[href="#catalog?section=${sectionID}"]`).count() === 1 &&
        await page.locator(`h2#catalog-section-${sectionID}`).count() === 1,
      `catalog exposes ${sectionID} navigation and heading`
    );
  }
  await catalogSearch.fill('Amazon');
  await page.waitForFunction(() => document.querySelectorAll('.provider-card[data-entry-id]').length === 2);
  assert(
    JSON.stringify((await page.locator('.provider-card').evaluateAll(cards => cards.map(card => card.getAttribute('data-entry-id')))).sort()) === JSON.stringify(['amazon-orders','prime-video-viewing']),
    'Amazon search exposes orders and Prime Video separately'
  );
  await catalogSearch.fill('order history');
  await page.waitForFunction(() => document.querySelectorAll('.provider-card').length === 1 && document.querySelector('.provider-card')?.getAttribute('data-entry-id') === 'amazon-orders');
  await catalogSearch.fill('nEtFlIx');
  await page.waitForFunction(() => document.querySelectorAll('.provider-card').length === 1 && document.querySelector('.provider-card')?.getAttribute('data-entry-id') === 'netflix-viewing');
  await page.locator('.provider-card[data-entry-id="netflix-viewing"] .provider-import-action').click();
  await page.locator('#netflix').waitFor();
  await page.locator('.workspace-gate .back-link[href="#catalog"]').click();
  await page.locator('.catalog').waitFor();
  assert(
    await catalogSearch.inputValue() === 'nEtFlIx' &&
      await page.locator('.provider-card').count() === 1,
    'returning from a guide restores the catalog search'
  );
  await catalogSearch.fill('CSV');
  await page.locator('.provider-card[data-entry-id="crunchyroll-profile"]').waitFor();
  await catalogSearch.fill('no-such-service-x332');
  await page.waitForFunction(() => document.querySelectorAll('.provider-card').length === 0);
  await catalogSearch.fill('');
  await page.waitForFunction(() => document.querySelectorAll('.provider-card').length === 18);
  const categoryLink = page.locator('.catalog-categories a[href="#catalog?section=viewing-history"]');
  await catalogSearch.fill('Amazon');
  await page.waitForFunction(() => document.querySelectorAll('.provider-card').length === 2);
  await categoryLink.focus();
  await categoryLink.press('Enter');
  await page.waitForFunction(() => location.hash === '#catalog?section=viewing-history' && document.activeElement?.id === 'catalog-section-viewing-history');
  assert(
    await page.locator('.provider-card[data-entry-id="netflix-viewing"]').isVisible() &&
      await page.locator('.provider-card[data-entry-id="amazon-orders"]').count() === 1 &&
      await page.locator('.provider-card').count() === 18 &&
      await catalogSearch.inputValue() === '',
    'category navigation clears search and restores all grouped workflows'
  );
  await route('#catalog', '.catalog');
  for (const [locale, historyTerm] of [['en','history'], ['es','historial'], ['fr','historique'], ['ru','история']]) {
    await page.locator(`[data-language="${locale}"]`).click();
    const search = page.locator('.catalog input[type="search"]');
    await search.fill('Amazon');
    await page.waitForFunction(() => document.querySelectorAll('.provider-card').length === 2);
    assert(
      await page.locator('.provider-card[data-entry-id="amazon-orders"]').isVisible() &&
        await page.locator('.provider-card[data-entry-id="prime-video-viewing"]').isVisible(),
      `Amazon search is available in ${locale}`
    );
    await search.fill(historyTerm);
    await page.locator('.provider-card[data-entry-id="crunchyroll-profile"]').waitFor();
    await search.fill('');
    await page.waitForFunction(() => document.querySelectorAll('.provider-card').length === 18);
    for (const width of [320, 390]) {
      await page.setViewportSize({width, height: 844});
      await assertNoHorizontalOverflow(`catalog discovery ${width}/${locale}`);
    }
    assert(!(await page.locator('.catalog').innerText()).includes('undefined'), `catalog copy is complete in ${locale}`);
  }
  await page.locator('[data-language="en"]').click();
  await page.setViewportSize({width: 1440, height: 1000});
  assert(
    await page.locator('mpr-header header[role="banner"]').count() === 1 &&
      await page.locator('mpr-footer footer[role="contentinfo"]').count() === 1 &&
      await page.locator('mpr-user').count() === 1,
    'mpr-ui must own one header, footer, and account surface'
  );
  assert(
    protectedRequests().length === 0,
    `public catalog made protected requests: ${protectedRequests().join(', ')}`
  );

  await page.setViewportSize({width: 390, height: 844});
  for (const providerID of [
    'netflix',
    'openai',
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
  ]) {
    await route(`#guide/${providerID}`, `#${providerID}`);
    assert(
      await page.locator(`#${providerID} .instruction-step`).count() > 0,
      `${providerID} guide must render instructions anonymously`
    );
    assert(
      await page.locator('.guide .page-heading [data-route]').count() === 0,
      `${providerID} guide hides private launch actions when signed out`
    );
    await assertInstructionImages(providerID);
    await assertNoHorizontalOverflow(`${providerID} anonymous guide`);
  }

  await route('#guide/netflix', '#netflix');
  assert(
    await page.locator('#netflix .instruction-step').count() === 6 &&
      await page.locator(
        '#netflix .guide-refs a[href="https://help.netflix.com/en/node/101917"]'
      ).count() === 1,
    'Netflix guide must remain complete and public'
  );
  await route('#guide/openai', '#openai');
  assert(
    await page.locator('#openai .instruction-step').count() === 7 &&
      await page.locator(
        '#openai .guide-refs a[href="https://help.openai.com/en/articles/7260999-how-do-i-export-my-chatgpt-history-and-data"]'
      ).count() === 1,
    'OpenAI guide must remain complete and public'
  );
  await route('#guide/amazon', '#amazon');
  assert(
    await page.locator('#amazon .instruction-step').count() === 6 &&
      await page.locator(
        '#amazon .guide-refs a[href="https://www.amazon.com/hz/privacy-central/data-requests/preview.html"]'
      ).count() === 1,
    'Amazon guide must remain complete and public'
  );
  for (const [entryID, href] of [
    ['amazon-orders', '#guide/amazon?topic=your-orders'],
    ['prime-video-viewing', '#app/viewing-history?import=prime-video'],
    ['facebook-posts', '#guide/facebook?topic=posts-photos'],
    ['facebook-messages', '#guide/facebook?topic=messages'],
    ['crunchyroll-profile', '#app/viewing-history?import=crunchyroll']
  ]) {
    await route('#catalog', '.catalog');
    assert(
      await page.locator(`.provider-card[data-entry-id="${entryID}"] :is(.provider-card-guide,.provider-import-action)`).getAttribute('href') === href,
      `${entryID} opens its relevant public guide topic`
    );
  }
  for (const locale of ['en','es','fr','ru']) {
    await page.locator(`[data-language="${locale}"]`).click();
    for (const [providerID, topics] of [
      ['amazon', ['your-orders','prime-video']],
      ['facebook', ['posts-photos','messages']]
    ]) {
      await route(`#guide/${providerID}`, `#${providerID}`);
      const stepCount = await page.locator(`#${providerID} .instruction-step`).count();
      const topicNotes = [];
      for (const topic of topics) {
        await route(`#guide/${providerID}?topic=${topic}`, `#${providerID} .instruction-step[aria-current="step"]`);
        assert(
          await page.locator(`#${providerID} .instruction-step`).count() === stepCount &&
            await page.locator(`#${providerID} .instruction-step[aria-current="step"]`).count() === 1,
          `${providerID}/${topic} preserves all guide steps and selects one in ${locale}`
        );
        const note = (await page.locator('.guide-topic-note').innerText()).trim();
        assert(note.length > 0 && !note.includes('undefined'), `${providerID}/${topic} has localized guidance in ${locale}`);
        topicNotes.push(note);
      }
      assert(new Set(topicNotes).size === topics.length, `${providerID} guide topics have distinct guidance in ${locale}`);
    }
  }
  await page.locator('[data-language="en"]').click();
  await route('#guide/crunchyroll', '#crunchyroll');
  assert(
    (await page.locator('#crunchyroll').innerText()).includes('history_date,series_or_collection,title,crunchyroll_status,format,crunchyroll_url') &&
      await page.getByRole('heading', {name: 'Crunchyroll CSV format', exact: true}).count() === 1,
    'Crunchyroll public guide explains the exact supported CSV format'
  );
  assert(await page.locator('.guide .provider-analysis-action').count() === 0, 'Crunchyroll guide keeps private import actions behind sign-in');
  await route('#credits', '.credits');
  assert(!(await page.locator('.credits').innerText()).includes('TMDB'), 'Credits exposes title-service setup');
  assert(
    protectedRequests().length === 0,
    `public guides or Credits made protected requests: ${protectedRequests().join(', ')}`
  );

  const protectedRequestCountBeforeResources = protectedRequests().length;
  await page.setViewportSize({width: 1440, height: 1000});
  await page.goto(`${baseURL}/resources/`, {waitUntil: 'domcontentloaded'});
  assert(
    await page.locator('.resource-card').count() === 15,
    'resource hub must expose fifteen current crawlable resources'
  );
  assert(
    await page.locator('link[rel="canonical"]').getAttribute('href') ===
      `${baseURL}/resources/`,
    'resource hub canonical does not use the final trailing-slash URL'
  );
  await page.evaluate(() => {
    const structuredData = document.querySelector('#structured-data')?.textContent;
    if (!structuredData) {
      throw new Error('resource hub structured data is missing');
    }
    JSON.parse(structuredData);
  });
  for (const resourcePath of [
    '/resources/netflix-viewing-history-csv/',
    '/resources/netflix-viewing-history-analyzer/',
    '/resources/chatgpt-data-export/',
    '/resources/whatsapp-chat-export/',
    '/resources/apple-passwords-export/'
  ]) {
    await page.setViewportSize({width: 390, height: 844});
    await page.goto(`${baseURL}${resourcePath}`, {waitUntil: 'domcontentloaded'});
    assert(
      await page.locator('h1').count() === 1 &&
        await page.locator('#quick-verdict-title').count() === 1 &&
        await page.locator('pre code').count() === 1 &&
        await page.locator('details').count() >= 3 &&
        await page.locator('a[rel~="author"]').count() === 1,
      `${resourcePath} is missing required public resource depth`
    );
    assert(
      await page.locator('link[rel="canonical"]').getAttribute('href') ===
        `${baseURL}${resourcePath}`,
      `${resourcePath} canonical does not match the final served URL`
    );
    assert(
      await page.locator('img[loading="lazy"]').evaluateAll((images) =>
        images.every(
          (image) =>
            Number(image.getAttribute('width')) > 0 &&
            Number(image.getAttribute('height')) > 0
        )
      ),
      `${resourcePath} has a lazy image without explicit dimensions`
    );
    await assertNoHorizontalOverflow(resourcePath);
  }
  assert(
    protectedRequests().length === protectedRequestCountBeforeResources,
    `public resources made protected requests: ${protectedRequests().join(', ')}`
  );

  await page.setViewportSize({width: 390, height: 844});
  await page.goto(`${baseURL}/tools/google-authenticator/`, {waitUntil: 'domcontentloaded'});
  assert(
    JSON.stringify(await page.locator('.breadcrumbs a').allTextContents()) === JSON.stringify(['Home', 'Tools']),
    'Authenticator breadcrumb must use Tools'
  );
  assert(
    await page.locator('h1').textContent() ===
      'Google Authenticator to Apple Passwords' &&
      await page.locator('[data-simulator]').count() === 1 &&
      await page.locator('#qr-images').count() === 1,
    'Google Authenticator tool must render its simulator and local QR input'
  );
  assert(
    await page.locator('[data-simulator-stage="start"] img[src="/images/tools/google-authenticator/google-authenticator-existing-accounts.png"]').count() === 1 &&
      await page.locator('[data-simulator-stage="start"] img[src*="google-authenticator-simulator-onboarding"]').count() === 0,
    'Google Authenticator walkthrough must start with an existing-accounts capture'
  );
  assert(
    await page.getByText('A fresh install cannot recreate missing codes.', {exact: false}).count() === 1 &&
      await page.getByText('Export the accounts you already have', {exact: true}).count() === 1 &&
      await page.getByText('This walkthrough exports what is already in Authenticator', {exact: false}).count() === 1 &&
    await page.locator('[data-simulator-stage="start"] a[href*="play.google.com"]').count() === 0,
    'Google Authenticator walkthrough must describe exporting existing accounts without an app-listing link'
  );
  await page.locator('[data-action="start-simulator"]').click();
  assert(
    await page.locator('[data-simulator-stage="export"]').count() === 1,
    'simulator must show the export step after start'
  );
  await page.locator('[data-action="next-stage"]').click();
  assert(
    await page.locator('[data-simulator-stage="save"]').count() === 1,
    'simulator must show the QR screenshot step after export'
  );
  await page.locator('[data-action="next-stage"]').click();
  assert(
    await page.locator('[data-simulator-stage="upload"]').count() === 1,
    'simulator must show the local upload step after saving a QR screenshot'
  );
  assert(
    await page.locator('#qr-images').getAttribute('multiple') !== null &&
      await page.locator('[data-local-only]').count() === 1,
    'tool must accept multiple QR screenshots and state local-only processing'
  );
  await page.locator('[data-action="next-stage"]').click();
  assert(
    await page.locator('[data-simulator-stage="apple"]').count() === 1,
    'simulator must show the Apple Passwords handoff step'
  );
  assert(
    protectedRequests().length === protectedRequestCountBeforeResources,
    `Google Authenticator tool made protected requests: ${protectedRequests().join(', ')}`
  );

  await page.setViewportSize({width: 1440, height: 1000});
  await page.goto(baseURL, {waitUntil: 'domcontentloaded'});
  await page.waitForFunction(
    () =>
      customElements.get('mpr-header') &&
      customElements.get('mpr-footer') &&
      window.MPRUI?.testing
  );
  await page.locator('.catalog').waitFor();
  await setSharedAuth(false);

  await page.setViewportSize({width: 1440, height: 1000});
  await route('#provider/netflix', '.catalog');
  assert(
    await page.evaluate(() => window.location.hash) === '#provider/netflix',
    'obsolete provider route must not be rewritten into a compatibility alias'
  );
  await route('#app/netflix', '.catalog');
  await route('#app/viewing-history', '.workspace-gate');
  assert(
    ['pending', 'unauthenticated'].includes(
      await page.locator('.workspace-gate-panel').getAttribute('data-auth-state')
    ) &&
      protectedRequests().length === 0,
    'unsettled or signed-out application route made a protected request'
  );

  await page.context().addCookies([
    {
      name: sessionCookie,
      value: sessionToken,
      url: baseURL,
      httpOnly: true,
      sameSite: 'Lax'
    }
  ]);
  await page.evaluate(() => {
    window.__downloadYourDataReadyEvents = 0;
    document.addEventListener('download-your-data:app-ready', () => {
      window.__downloadYourDataReadyEvents += 1;
    });
  });
  await setSharedAuth(true);
  await page.locator('.media-workspace').waitFor();
  await page.waitForFunction(() => window.__downloadYourDataReadyEvents === 1);
  assert(
    await page.locator('.media-workspace h1').textContent() === 'Viewing history',
    'authenticated lifecycle did not hydrate the Netflix workspace'
  );
  assert(
    protectedRequests().some((rawURL) => rawURL === `${baseURL}/api/capabilities`) &&
      protectedRequests().some(
        (rawURL) => rawURL === `${baseURL}/api/providers/netflix`
      ),
    'authenticated lifecycle did not make the required protected requests'
  );

  await route('#app/viewing-history?import=netflix', '[data-media-import="netflix"]');
  await page.locator('#media-files').setInputFiles(validCSV);
  const readySnapshot = await waitForSnapshot(
    (value) => value.active_generation?.state === 'ready',
    'ready Netflix generation'
  );
  assert(
    readySnapshot.active_generation.analysis_level === 'local',
    'Netflix import did not produce the private base analysis generation'
  );
  await page.locator('.media-import-status').waitFor();
  await route('#app/viewing-history', '.media-workspace .media-filters');
  await page.getByRole('tab', {name: 'Overview'}).waitFor();
  assert(await page.locator('.media-workspace [role=alert]').count() === 1, 'unavailable title analysis must retain the raw report and show an analysis error');
  await page.waitForFunction(expected => document.querySelector('[data-media-kpi="activities"]')?.textContent === String(expected),readySnapshot.active_generation.activity_count);
  await page.setViewportSize({width: 390, height: 844});
  await assertNoHorizontalOverflow('authenticated Netflix workspace');
  await page.setViewportSize({width: 1440, height: 1000});

  await setSharedAuth(false);
  await page.locator(
    '.workspace-gate-panel[data-auth-state="unauthenticated"]'
  ).waitFor();
  assert(
    await page.locator('.media-workspace, .media-metrics, #media-files').count() === 0,
    'shared unauthenticated lifecycle did not clear protected workspace UI'
  );
  const requestCountAfterLogout = protectedRequests().length;
  await page.waitForTimeout(500);
  assert(
    protectedRequests().length === requestCountAfterLogout,
    'protected polling continued after shared logout'
  );

  await route('#catalog', '.catalog');
  await assertAnalysisActionsHidden('after leaving a signed-out workspace');
  await route('#guide/google', '#google');
  assert(
    await page.locator('#google .instruction-step').count() === 7,
    'public guides must remain usable after logout'
  );

  await route(
    '#app/openai',
    '.workspace-gate-panel[data-auth-state="unauthenticated"]'
  );
  await setSharedAuth(true);
  await page.locator('.openai-workspace').waitFor();
  assert(
    await page.locator('.openai-prepare').count() === 1 &&
      await page.locator('.openai-command').count() === 0,
    'OpenAI workspace must not expose the retired unscoped operator commands'
  );

  await route('#catalog', '.catalog');
  assert(await viewingHistoryShortcut.isVisible(), 'sign-in reveals the viewing history shortcut');
  await assertAnalysisActionLayout();
  assert(
    JSON.stringify((await catalogAnalysisActions.allTextContents()).map(text => text.trim())) ===
      JSON.stringify(['Data analysis']) && await page.locator('.catalog .provider-import-action').count()===4,
    'catalog offers four platform imports and conversation analysis'
  );
  for (const [entryID, routeName, expectedHash] of [
    ['netflix-viewing', 'viewing-history', '#app/viewing-history?import=netflix'],
    ['openai-conversations', 'openai', '#app/openai'],
    ['prime-video-viewing', 'viewing-history', '#app/viewing-history?import=prime-video'],
    ['youtube-history', 'viewing-history', '#app/viewing-history?import=youtube'],
    ['crunchyroll-profile', 'viewing-history', '#app/viewing-history?import=crunchyroll']
  ]) {
    await page.locator(
      `.provider-card[data-entry-id="${entryID}"] :is(.provider-analysis-action,.provider-import-action)`
    ).click();
    await page.locator(routeName === 'openai' ? '.openai-workspace' : '.media-workspace').waitFor();
    assert(
      await page.evaluate(() => location.hash) === expectedHash,
      `${entryID} opens the expected private workspace`
    );
    if (routeName === 'viewing-history') {
      const importButton = page.locator('[data-media-import]');
      await importButton.waitFor();
      assert(await importButton.evaluate(button => button === document.activeElement), 'catalog import focuses its platform file picker');
      assert(await importButton.evaluate(button=>Boolean(button.compareDocumentPosition(document.querySelector('.media-import-actions a'))&Node.DOCUMENT_POSITION_FOLLOWING)),'platform upload precedes its dashboard action');
      assert(await page.locator('.media-upload').count()===0,'platform import contains a redundant upload panel');
      assert(await page.locator('.media-workspace .guide-card').count()===1,'platform import includes its export instructions');
    }
    await route('#catalog', '.catalog');
  }
  await route('#guide/netflix', '#netflix');
  assert(
    await page.locator('.guide .page-heading a[href="#app/viewing-history?import=netflix"]').isVisible(),
    'sign-in reveals the private launch action on the guide'
  );
  await route('#catalog', '.catalog');
  await setSharedAuth(false);
  await assertAnalysisActionsHidden('immediately after sign-out');

  const unexpectedExternalRequests = requestURLs.filter((rawURL) => {
    if (rawURL.startsWith('about:') || rawURL.startsWith('data:')) {
      return false;
    }
    return (
      !rawURL.startsWith(`${baseURL}/`) &&
      rawURL !== baseURL &&
      !isCurrentLoopAwareRequest(rawURL) &&
      !rawURL.startsWith('https://accounts.google.com/') &&
      !rawURL.startsWith('https://cdn.jsdelivr.net/') &&
      !rawURL.startsWith('https://lh3.googleusercontent.com/')
    );
  });
  assert(
    unexpectedExternalRequests.length === 0,
    `browser made unexpected external requests: ${unexpectedExternalRequests.join(', ')}`
  );
  assert(
    requestedAsset(loopAwarePixelURL) &&
      requestURLs.some((rawURL) => rawURL.startsWith(loopAwareVisitURLPrefix)),
    'browser did not send the current LoopAware telemetry'
  );
  assert(
    requestedAsset(
      'https://cdn.jsdelivr.net/gh/MarcoPoloResearchLab/mpr-ui@latest/mpr-ui.css'
    ) &&
      requestedAsset(
        'https://cdn.jsdelivr.net/gh/MarcoPoloResearchLab/mpr-ui@latest/mpr-ui-config.js'
      ) &&
      requestedAsset(
        'https://cdn.jsdelivr.net/gh/MarcoPoloResearchLab/mpr-ui@latest/mpr-ui.js'
      ),
    'browser did not load the complete mpr-ui@latest bootstrap'
  );
  assert(browserErrors.length === 0, `browser errors: ${browserErrors.join(' | ')}`);
}
