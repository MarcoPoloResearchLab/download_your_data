async page => {
  const baseURL='__BASE_URL__';
  const assert=(condition,message)=>{if(!condition)throw new Error(message);};
  const errors=[];page.on('pageerror',error=>errors.push(error.message));
  await page.context().addCookies([{name:'__SESSION_COOKIE__',value:'__SESSION_TOKEN__',url:baseURL,httpOnly:true,sameSite:'Lax'}]);
  await page.setViewportSize({width:1440,height:1000});
  await page.goto(`${baseURL}/#app/viewing-history`,{waitUntil:'domcontentloaded'});
  await page.waitForFunction(()=>window.MPRUI?.testing);
  await page.evaluate(()=>window.MPRUI.testing.authenticate(document.querySelector('#app-header'),{user_id:'browser-media-user',user_email:'browser@example.invalid',user_display_name:'Media contract',user_avatar_url:'https://lh3.googleusercontent.com/a/browser-contract',display:'Media contract',avatar_url:'https://lh3.googleusercontent.com/a/browser-contract'}));
  await page.locator('.media-workspace').waitFor().catch(async failure=>{
    throw new Error(`${failure.message}; page errors: ${errors.join('; ')}; notices: ${(await page.locator('[role="alert"],.notice').allTextContents()).join('; ')}`);
  });
  const crunchyrollImport = page.getByRole('button', {name: 'Crunchyroll CSV', exact: true});
  assert(await crunchyrollImport.isVisible(), 'empty viewing history exposes the Crunchyroll CSV import');
  await page.setViewportSize({width: 320, height: 900});
  assert(await crunchyrollImport.isVisible(), 'Crunchyroll CSV import is visible on narrow displays');
  assert(
    await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth),
    'empty viewing history overflows on narrow displays'
  );
  await page.setViewportSize({width: 1440, height: 1000});
  await page.locator('[data-media-action="add-files"]').click();
  await page.locator('#media-files').setInputFiles('__VIEWING_CSV__');
  await page.waitForFunction(()=>document.querySelector('[data-media-chart="genres"] .bar-row'));
  assert(await page.locator('dialog[open]').count()===0,'automatic import opened a permission dialog');
  await page.locator('[data-media-action="add-files"]').click();
  await page.locator('#media-files').setInputFiles('__PRIME_ZIP__');
  await page.waitForFunction(()=>document.querySelector('[data-media-kpi="activities"]')?.textContent==='2');
  await page.waitForFunction(()=>document.querySelector('[data-media-chart="media-types"]')?.textContent.includes('2'));
  await page.locator('.media-processing').waitFor({state:'detached'});
  assert(await page.locator('[data-media-provider="crunchyroll"]').count()===1,'Crunchyroll service filter is missing');
  const names=['monthly','media-types','genres','original-languages','weekday-genres','year-genres'];
  for(const name of names)assert(await page.locator(`[data-media-chart="${name}"]`).isVisible(),`missing ${name} chart`);
  assert(await page.locator('[data-media-view]').count()===2,'redundant report tabs remain');
  assert(await page.locator('.media-workspace').innerText().then(text=>!/tmdb|consent|permission|enrich/i.test(text)),'technical setup is visible');
  assert(await page.locator('[data-media-action="apply-filters"]').count()===0,'manual filter action remains');
  await page.locator('[data-media-provider="netflix"]').click();
  await page.waitForFunction(()=>document.querySelector('[data-media-kpi="activities"]')?.textContent==='1');
  assert(!await page.locator('[data-media-kpi="watch-time"]').isVisible(),'Netflix time falsely uses metadata runtime');
  await page.locator('[data-media-provider="all"]').click();
  await page.locator('#media-title-filter').fill('No matching title');
  await page.waitForFunction(()=>document.querySelector('[data-media-kpi="activities"]')?.textContent==='0');
  for(const name of names)assert(await page.locator(`[data-media-chart="${name}"] .empty-copy`).isVisible(),`${name} has no empty state`);
  await page.locator('#media-title-filter').fill('');
  await page.waitForFunction(()=>document.querySelector('[data-media-kpi="activities"]')?.textContent==='2');
  const downloadPromise=page.waitForEvent('download');await page.locator('[data-media-action="export"]').click();
  const download=await downloadPromise;const stream=await download.createReadStream();let csv='';for await(const chunk of stream)csv+=chunk.toString('utf8');
  assert(csv.includes('netflix,activity')&&csv.includes('prime-video,playback'),'CSV lost a service');
  const chooseView=async view=>{await page.locator(`[data-media-view="${view}"]`).click();await page.locator(`[data-media-panel="${view}"]`).waitFor();};
  await chooseView('history');assert(await page.getByText('Synthetic Film',{exact:true}).count()===1&&!await page.getByText('Private search words',{exact:true}).count(),'shared film did not group or history includes unselected datasets');
  await chooseView('overview');
  for(const locale of ['es','fr','ru','en']){await page.locator(`[data-language="${locale}"]`).click();await page.waitForFunction(locale=>document.documentElement.lang===locale,locale);assert(!await page.locator('.media-workspace').innerText().then(text=>text.includes('undefined')),'missing localized text');}
  for(const width of [1440,736,360,320]){await page.setViewportSize({width,height:900});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth),`page overflows at ${width}`);for(const name of names)assert(await page.locator(`[data-media-chart="${name}"]`).isVisible(),`${name} hidden at ${width}`);}
  await page.screenshot({path:'__SCREENSHOT_ROOT__/f024-narrow.png',fullPage:true});await page.setViewportSize({width:1440,height:1000});await page.screenshot({path:'__SCREENSHOT_ROOT__/f024-wide.png',fullPage:true});
  assert(await page.evaluate(()=>![...Object.values(localStorage),...Object.values(sessionStorage)].some(value=>value.includes('Synthetic Film'))),'private history persisted in browser storage');
  const crunchyrollCSV='\ufeff"history_date","series_or_collection","title","crunchyroll_status","format","crunchyroll_url"\r\n2026-02-03,Synthetic Anime,First Episode,Watched,Episode,https://www.crunchyroll.com/watch/G00000001/first-episode\r\n2026-02-04,Synthetic Movie,Synthetic Movie,15m left,Movie,https://www.crunchyroll.com/watch/G00000002/synthetic-movie\r\n';
  const selectCrunchyrollFile=async(csv=crunchyrollCSV)=>page.evaluate(csv=>{
    const transfer=new DataTransfer();
    transfer.items.add(new File([csv],'crunchyroll.csv',{type:'text/csv'}));
    const input=document.querySelector('#media-files');
    input.files=transfer.files;
    input.dispatchEvent(new Event('change',{bubbles:true}));
  },csv);
  let crunchyrollUploads=0;
  const trackCrunchyrollUpload=request=>{if(request.method()==='PUT'&&request.url().endsWith('/api/providers/crunchyroll'))crunchyrollUploads++;};
  page.on('request',trackCrunchyrollUpload);
  await page.evaluate(()=>{
    const originalText=Blob.prototype.text;
    window.crunchyrollInspectionStarted=false;
    Blob.prototype.text=function(){
      Blob.prototype.text=originalText;
      window.crunchyrollInspectionStarted=true;
      return new Promise(resolve=>{window.releaseCrunchyrollInspection=()=>originalText.call(this).then(resolve);});
    };
  });
  await page.locator('[data-media-action="add-files"]').click();
  await selectCrunchyrollFile();
  await page.waitForFunction(()=>window.crunchyrollInspectionStarted===true);
  await page.locator('[data-media-action="cancel-upload"]').click();
  await page.evaluate(()=>window.releaseCrunchyrollInspection());
  assert(crunchyrollUploads===0,'cancelled header inspection started an upload');
  let netflixReplacements=0;
  const trackNetflixReplacement=request=>{if(request.method()==='POST'&&request.url().endsWith('/api/providers/netflix/generations'))netflixReplacements++;};
  page.on('request',trackNetflixReplacement);
  await page.locator('[data-media-action="add-files"]').click();
  await selectCrunchyrollFile(crunchyrollCSV.replace('"history_date"','"history_dates"'));
  await page.waitForFunction(()=>document.querySelector('[role="alert"]')?.textContent.includes('Choose one file'));
  assert(netflixReplacements===0&&crunchyrollUploads===0,'malformed Crunchyroll header created a provider replacement');
  page.off('request',trackNetflixReplacement);
  await page.locator('.media-workspace .back-link[href="#catalog"]').click();
  await page.locator('.catalog').waitFor();
  await page.locator('.provider-card[data-entry-id="crunchyroll-profile"] .provider-analysis-action').click();
  await page.locator('.media-workspace').waitFor();
  await page.waitForFunction(() =>
    location.hash === '#app/viewing-history?import=crunchyroll' &&
    document.activeElement?.textContent === 'Crunchyroll CSV'
  );
  assert(await page.locator('.media-upload').isVisible(), 'catalog Crunchyroll import opens the upload panel with existing sources');
  const selectDedicatedFile=async file=>{
    const [chooser]=await Promise.all([page.waitForEvent('filechooser'),crunchyrollImport.press('Enter')]);
    await chooser.setFiles(file);
    return chooser.element();
  };
  const generationCreates=[];
  const trackGenerationCreate=request=>{
    if(request.method()==='POST'&&/\/api\/providers\/(netflix|prime-video)\/generations$/.test(request.url()))
      generationCreates.push(request.url());
  };
  page.on('request',trackGenerationCreate);
  for(const otherFile of ['__VIEWING_CSV__','__PRIME_ZIP__']){
    const picker=await selectDedicatedFile(otherFile);
    await page.getByText('Choose a Crunchyroll viewing history CSV.',{exact:true}).waitFor({timeout:5000});
    assert(await picker.getAttribute('accept')==='.csv,text/csv','the dedicated picker offers files from other providers');
    assert(generationCreates.length===0&&crunchyrollUploads===0,'the Crunchyroll picker started a replacement for a different file');
  }
  page.off('request',trackGenerationCreate);
  await selectDedicatedFile('__CRUNCHYROLL_CSV__');
  await page.waitForFunction(()=>document.querySelector('[data-media-kpi="activities"]')?.textContent==='6');
  await page.locator('[data-media-provider="crunchyroll"]').click();
  await page.waitForFunction(()=>document.querySelector('[data-media-kpi="activities"]')?.textContent==='4');
  await page.getByText('About this report',{exact:true}).click();
  const about=await page.locator('.media-about').innerText();
  assert(about.includes('Crunchyroll history entries')&&about.includes('Prime playback records with zero or unknown duration'),'report notes misstate activity with unknown duration');
  await page.route('**/api/providers/crunchyroll',async route=>{
    if(route.request().method()==='PUT')await route.fulfill({status:412,contentType:'application/json',body:'{"error":{"code":"precondition_failed"}}'});
    else await route.continue();
  });
  await page.locator('[data-media-action="add-files"]').click();
  await selectCrunchyrollFile();
  await page.waitForFunction(()=>document.querySelector('[role="alert"]')?.textContent.includes('another tab'));
  assert(crunchyrollUploads===2,'stale replacement retried automatically');
  assert(await page.locator('[data-media-kpi="activities"]').textContent()==='4','stale replacement lost active history');
  await page.unroute('**/api/providers/crunchyroll');
  page.off('request',trackCrunchyrollUpload);
  assert(!await page.locator('[data-media-kpi="watch-time"]').isVisible(),'Crunchyroll acquired invented watch time');
  await chooseView('history');
  const historyTitles=page.locator('[data-media-history-title]');
  const series=page.locator('[data-media-history-title="series"]');
  const movie=page.locator('[data-media-history-title="movie"]');
  assert(await historyTitles.count()===2&&await series.count()===1&&await movie.count()===1,'Crunchyroll episodes and movie rewatches did not group into two titles');
  assert(!await page.getByText('First Episode',{exact:true}).isVisible(),'episode is visible in collapsed history');
  const childHistory=url=>url.pathname==='/api/viewing-history'&&url.searchParams.has('title_id');
  await page.route(childHistory,route=>{
    const url=new URL(route.request().url());
    url.searchParams.set('limit','1');
    return route.continue({url:url.href});
  });
  const seriesSummary=series.locator(':scope > summary');
  await seriesSummary.press('Enter');
  await series.getByText('Second Episode',{exact:true}).waitFor();
  assert(!await series.getByText('First Episode',{exact:true}).isVisible(),'episode pagination did not request a bounded page');
  await series.getByRole('button',{name:'Load more',exact:true}).click();
  await series.getByText('First Episode',{exact:true}).waitFor({timeout:5000});
  await page.unroute(childHistory);
  await seriesSummary.focus();
  const summaryBeforeRefresh=await seriesSummary.elementHandle();
  await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));
  await page.waitForFunction(summary=>!summary.isConnected,summaryBeforeRefresh);
  assert(await seriesSummary.evaluate(summary=>document.activeElement===summary),'automatic refresh lost disclosure focus');
  await movie.locator(':scope > summary').click();
  await movie.locator('.media-records > tbody > tr').nth(1).waitFor();
  await movie.locator('.media-records details > summary').last().click();
  await movie.getByText('15m left',{exact:true}).waitFor();
  assert(await series.getByText('Second Episode',{exact:true}).isVisible(),'opening the movie closed the series');
  await page.setViewportSize({width:320,height:900});
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth),'expanded history overflows at 320 pixels');
  await page.setViewportSize({width:1440,height:1000});
  await page.locator('#media-title-filter').fill('First Episode');
  await page.waitForFunction(()=>document.querySelectorAll('[data-media-history-title]').length===1);
  assert(!await series.getByText('Second Episode',{exact:true}).isVisible(),'title filter kept stale episode entries');
  await seriesSummary.click();
  await series.getByText('First Episode',{exact:true}).waitFor();
  assert(!await series.getByText('Second Episode',{exact:true}).isVisible(),'expanded history ignores the episode-name filter');
  await seriesSummary.click();
  await series.locator('.media-records').waitFor({state:'detached'});
  const firstEpisodeRequest=url=>childHistory(url)&&url.searchParams.get('title')==='First Episode';
  let releaseChild;
  const blockedChild = new Promise(resolve=>{releaseChild=resolve;});
  await page.route(firstEpisodeRequest,async route=>{
    const response=await route.fetch();
    await blockedChild;
    await route.fulfill({response});
  });
  await seriesSummary.click();
  await series.getByRole('status').getByText('Loading',{exact:true}).waitFor();
  const cancelledChild=page.waitForEvent('requestfailed',{
    predicate:request=>firstEpisodeRequest(new URL(request.url())),timeout:5000
  });
  const secondEpisodeReport=page.waitForResponse(response=>{
    const url=new URL(response.url());
    return url.pathname==='/api/viewing-history'&&!childHistory(url)&&url.searchParams.get('title')==='Second Episode';
  });
  await page.locator('#media-title-filter').fill('Second Episode');
  await cancelledChild;
  await secondEpisodeReport;
  releaseChild();
  await page.unroute(firstEpisodeRequest);
  await page.locator('[data-media-history-title="series"]:not([open])').waitFor();
  await seriesSummary.click();
  await series.getByText('Second Episode',{exact:true}).waitFor({timeout:5000});
  assert(!await series.getByText('First Episode',{exact:true}).isVisible(),'obsolete episode request changed the filtered history');
  await page.locator('[data-media-action="clear-filters"]').click();
  await page.waitForFunction(()=>document.querySelectorAll('[data-media-history-title]').length>1);
  await page.locator('[data-media-provider="crunchyroll"]').click();
  await page.waitForFunction(()=>document.querySelectorAll('[data-media-history-title]').length===2);
  const crunchyDownloadPromise=page.waitForEvent('download');
  await page.locator('[data-media-action="export"]').click();
  const crunchyDownload=await crunchyDownloadPromise;
  const crunchyStream=await crunchyDownload.createReadStream();let crunchyCSV='';
  for await(const chunk of crunchyStream)crunchyCSV+=chunk.toString('utf8');
  assert(crunchyCSV.includes('crunchyroll,')&&crunchyCSV.includes('15m left'),'Crunchyroll export lost source evidence');
  await page.reload({waitUntil:'domcontentloaded'});
  await page.waitForFunction(()=>window.MPRUI?.testing);
  await page.evaluate(()=>window.MPRUI.testing.authenticate(document.querySelector('#app-header'),{user_id:'browser-media-user',user_email:'browser@example.invalid',user_display_name:'Media contract'}));
  await page.locator('[data-media-provider="crunchyroll"]').waitFor();
  await page.locator('[data-media-action="manage-files"]').click();
  await page.locator('[data-media-action="delete-crunchyroll"]').click();
  await page.locator('[data-media-confirm="true"]').click();
  await page.waitForFunction(()=>!document.querySelector('[data-media-action="delete-crunchyroll"]'));
  await page.locator('[data-media-provider="all"]').click();
  await chooseView('overview');
  await page.waitForFunction(()=>document.querySelector('[data-media-kpi="activities"]')?.textContent==='2');
  assert(errors.length===0,errors.join('; '));
}
