async page => {
  const baseURL='__BASE_URL__';
  const assert=(condition,message)=>{if(!condition)throw new Error(message);};
  const errors=[];page.on('pageerror',error=>errors.push(error.message));
  await page.context().addCookies([{name:'__SESSION_COOKIE__',value:'__SESSION_TOKEN__',url:baseURL,httpOnly:true,sameSite:'Lax'}]);
  await page.setViewportSize({width:1440,height:1000});
  await page.goto(`${baseURL}/#app/viewing-history`,{waitUntil:'domcontentloaded'});
  await page.waitForFunction(()=>window.MPRUI?.testing);
  await page.locator('.workspace-gate').waitFor();
  await page.locator('#app-header[data-mpr-auth-status="unauthenticated"]').waitFor();
  await page.evaluate(()=>window.MPRUI.testing.authenticate(document.querySelector('#app-header'),{user_id:'browser-media-user',user_email:'browser@example.invalid',user_display_name:'Media contract',user_avatar_url:'https://lh3.googleusercontent.com/a/browser-contract',display:'Media contract',avatar_url:'https://lh3.googleusercontent.com/a/browser-contract'}));
  await page.locator('.media-workspace').waitFor().catch(async failure=>{
    throw new Error(`${failure.message}; page errors: ${errors.join('; ')}; notices: ${(await page.locator('[role="alert"],.notice').allTextContents()).join('; ')}`);
  });
  let phase='stale Netflix failure';
  try {
  const waitForProvider=async (provider, ready)=>{
    const deadline=Date.now()+10000;
    while (Date.now()<deadline) {
      const response=await page.request.get(`${baseURL}/api/providers/${provider}`);
      if (response.ok()&&ready(await response.json())) return;
      await page.waitForTimeout(25);
    }
    throw new Error(`${provider} did not reach the expected provider state`);
  };
  const capabilities=await (await page.request.get(`${baseURL}/api/capabilities`)).json();
  const mutationHeaders={Origin:baseURL,'X-CSRF-Token':capabilities.csrf_token};
  const netflixGenerations=`${baseURL}/api/providers/netflix/generations`;
  const rejectedImport=await page.request.post(netflixGenerations,{headers:mutationHeaders,data:{analysis_level:'local'}});
  assert(rejectedImport.status()===201,'could not create the invalid Netflix import fixture');
  const failedID=(await rejectedImport.json()).generation.id;
  const rejectedCSV=await page.request.put(`${netflixGenerations}/${failedID}/viewing-activity`,{
    headers:{...mutationHeaders,'Content-Type':'text/csv'},data:'Title\nSynthetic Invalid\n'
  });
  assert(rejectedCSV.status()===202,'could not submit the invalid Netflix import fixture');
  await waitForProvider('netflix', snapshot=>snapshot.latest_failed_generation?.id===failedID&&!snapshot.active_generation);
  const refreshed=page.waitForResponse(response=>response.url().includes('/api/viewing-history?'));
  await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));
  await refreshed;
  await page.waitForLoadState('networkidle');
  assert(await page.locator('.media-workspace [role="alert"]').count()===0,'old failed Netflix import appeared as a current analysis failure');
  const workspace=page.locator('.media-workspace');
  const importError=page.getByText('Choose a file in the required format for this service.',{exact:true});
  const activities=count=>page.waitForFunction(count=>document.querySelector('[data-media-kpi="activities"]')?.textContent===String(count),count);
  const openImport=async (provider,entry,guide)=>{
    await page.evaluate(()=>{location.hash='#catalog';});
    await page.locator(`[data-entry-id="${entry}"] .provider-import-action`).click();
    const picker=workspace.locator('#media-files');
    await workspace.locator(`button[data-media-import="${provider}"]`).waitFor();
    assert(await workspace.locator('input[type=file]').count()===1&&!await picker.getAttribute('multiple'),'provider import exposes multiple or mixed file controls');
    assert(await workspace.locator(`#${guide}.guide-card`).isVisible(),'provider instructions are missing');
    assert(await workspace.locator('[data-media-view]').count()===0,'provider import contains the shared analysis dashboard');
    return picker;
  };
  const dashboard=async ()=>{
    await workspace.getByRole('link',{name:'View dashboard',exact:true}).click();
    await workspace.locator('[data-media-view="overview"]').waitFor();
    assert(await workspace.locator('input[type=file]').count()===0,'shared dashboard displays a generic upload control');
    assert(await page.locator('#header-context').textContent()==='','shared dashboard repeats its heading in the header');
  };
  const sourceReady=async (provider, label)=>{
    await waitForProvider(provider, snapshot=>snapshot.active_generation?.analysis_level==='tmdb');
    await workspace.getByText(`Imported · ${label}`,{exact:true}).waitFor();
  };
  const reviewReplacement=async(provider,file,aliases,{cancelFirst=false,reenter=false}={})=>{
    const providerURL=`${baseURL}/api/providers/${provider}`;
    const before=await (await page.request.get(providerURL)).json();
    const priorID=before.active_generation.id;
    const panel=workspace.locator(`[data-media-review-provider="${provider}"]`);
    const upload=()=>workspace.locator('#media-files').setInputFiles(file);
    await upload();
    await panel.waitFor({timeout:5000});
    assert(await workspace.locator('#media-files').count()===0,'mapping review retained an upload control');
    assert(await workspace.locator('[data-media-action="cancel-prime-video"]').count()===0,'generic review retained the Prime generation cancel action');
    assert(await workspace.locator('.media-processing').count()===0,'paused mapping review kept busy processing');
    assert(!await panel.innerText().then(text=>text.includes('Synthetic Film')||text.includes('Private search words')),'mapping panel exposed source row values');
    await page.setViewportSize({width:320,height:900});
    assert(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth),'generic mapping review overflows at 320 pixels');
    assert(await panel.locator('select').evaluateAll(fields=>fields.every(field=>field.labels.length>0&&field.getAttribute('aria-describedby'))),'mapping fields lack accessible labels or hints');
    await page.setViewportSize({width:1440,height:1000});
    assert((await (await page.request.get(providerURL)).json()).active_generation.id===priorID,'staged mapping changed active history');
    if(cancelFirst){
      const cancelled=page.waitForResponse(response=>response.request().method()==='DELETE'&&response.url().includes(`/api/import-reviews/${provider}/`));
      await panel.locator('[data-media-mapping-action="cancel"]').click();
      assert((await cancelled).status()===204,'generic mapping cancellation failed');
      await workspace.locator(`[data-media-import="${provider}"]`).waitFor();
      assert(await workspace.locator(`[data-media-import="${provider}"]`).evaluate(button=>document.activeElement===button),'cancelled review lost keyboard focus');
      assert((await (await page.request.get(providerURL)).json()).active_generation.id===priorID,'mapping cancellation changed active history');
      await upload();await panel.waitFor();
    }
    if(reenter){
      await workspace.getByRole('link',{name:'View dashboard',exact:true}).click();
      await workspace.locator(`.media-mapping-review a[href="#app/viewing-history?import=${provider}"]`).click();
      await panel.waitFor();
    }
    const listed=await page.request.get(`${baseURL}/api/import-reviews?provider=${provider}`);
    assert(listed.ok(),'pending import reviews could not be loaded');
    const reviewList=await listed.json();
    const review=reviewList.reviews.find(review=>review.provider===provider);
    assert(review&&review.datasets.length>0,'the pending generic review is missing');
    assert(await panel.locator('[data-media-mapping-dataset]').count()===review.datasets.length,'a dataset is missing from the review');
    const confirm=panel.locator('[data-media-mapping-action="confirm"]');
    assert(!await confirm.isEnabled(),'an incomplete review enabled confirmation');
    for(const dataset of review.datasets){
      for(const spec of dataset.fields){
        const target=panel.locator(`select[data-media-dataset="${dataset.id}"][data-media-mapping-field="${spec.id}"]`);
        const expected=dataset.defaults[spec.id]===undefined||dataset.defaults[spec.id]===null?'':String(dataset.defaults[spec.id]);
        assert(await target.inputValue()===expected,`default mapping changed for ${dataset.id}/${spec.id}`);
        const name=(aliases[dataset.id]||aliases)[spec.id];
        if(name!==undefined){
          const column=dataset.profile.columns.find(column=>column.name===name);
          assert(column,`fixture column ${name} is missing`);
          await target.selectOption(String(column.id));
        }
      }
    }
    assert(await confirm.isEnabled(),'complete dataset mappings did not enable confirmation');
    const fields=panel.locator('select[data-media-mapping-field]');
    const first=fields.nth(0),second=fields.nth(1);
    const firstValue=await first.inputValue(),secondValue=await second.inputValue();
    await second.selectOption(firstValue);
    assert(!await confirm.isEnabled(),'duplicate source columns enabled confirmation');
    await second.selectOption(secondValue);
    await page.locator('[data-language="es"]').click();
    assert(await first.inputValue()===firstValue,'locale redraw discarded a manual mapping');
    await page.locator('[data-language="en"]').click();
    const confirmed=page.waitForResponse(response=>response.request().method()==='PUT'&&response.url().includes(`/api/import-reviews/${provider}/`)&&response.url().endsWith('/column-mapping'));
    await confirm.click();
    const response=await confirmed;
    assert(response.status()===202,`generic mapping confirmation failed: ${await response.text()}`);
    assert(Object.keys(response.request().postDataJSON().datasets).length===review.datasets.length,'confirmation omitted a dataset');
    await panel.waitFor({state:'detached'});
  };
  assert(await workspace.locator('input[type=file]').count()===0,'empty shared dashboard displays a generic upload control');
  phase='Netflix import';
  const netflixPicker=await openImport('netflix','netflix-viewing','netflix');
  await page.setViewportSize({width:320,height:900});
  assert(await workspace.locator('button[data-media-import="netflix"]').isVisible(),'platform import button is hidden on narrow displays');
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth),'platform import overflows on narrow displays');
  await page.setViewportSize({width:1440,height:1000});
  await netflixPicker.setInputFiles('__PRIME_ZIP__');
  await importError.waitFor();
  await netflixPicker.setInputFiles('__VIEWING_CSV__');
  await sourceReady('netflix','Netflix');
  phase='Prime Video import';
  const primePicker=await openImport('prime-video','prime-video-viewing','amazon');
  assert(await workspace.locator('[data-guide-topic="prime-video"]').isVisible(),'Prime Video instructions do not select the Prime data request');
  await primePicker.setInputFiles('__VIEWING_CSV__');
  await importError.waitFor();
  await primePicker.setInputFiles('__PRIME_ZIP__');
  await sourceReady('prime-video','Prime Video');
  phase='Prime Video generic review';
  await reviewReplacement('prime-video','__GENERIC_PRIME_ZIP__',{viewing:{title:'Program',date:'Watched on'},searches:{title:'Query',date:'Requested at'}},{cancelFirst:true,reenter:true});
  await sourceReady('prime-video','Prime Video');
  await dashboard();
  await activities(2);
  await page.waitForFunction(()=>document.querySelector('[data-media-chart="genres"] .bar-row'));
  assert(await page.locator('dialog[open]').count()===0,'automatic import opened a permission dialog');
  await page.locator('.media-processing').waitFor({state:'detached'});
  assert(await page.locator('[data-media-provider="crunchyroll"]').count()===1,'Crunchyroll service filter is missing');
  phase='shared dashboard';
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
  phase='Crunchyroll import';
  const crunchyrollPicker=await openImport('crunchyroll','crunchyroll-profile','crunchyroll');
  assert(await workspace.locator('.guide-csv-header').textContent()==='history_date,series_or_collection,title,crunchyroll_status,format,crunchyroll_url','Crunchyroll importer omits its required header');
  const selectMalformedCrunchyroll=()=>crunchyrollPicker.evaluate(input=>{
    const transfer=new DataTransfer();
    transfer.items.add(new File(['Unusable\nSynthetic Item\n'],'crunchyroll.csv',{type:'text/csv'}));
    input.files=transfer.files;
    input.dispatchEvent(new Event('change',{bubbles:true}));
  });
  let crunchyrollUploads=0;
  const trackCrunchyrollUpload=request=>{if(request.method()==='PUT'&&request.url().endsWith('/api/providers/crunchyroll'))crunchyrollUploads++;};
  page.on('request',trackCrunchyrollUpload);
  let reachedUpload, releaseUpload;
  const uploadReached=new Promise(resolve=>{reachedUpload=resolve;});
  const blockedUpload=new Promise(resolve=>{releaseUpload=resolve;});
  const cancelledUpload=async route=>{
    if(route.request().method()!=='PUT')return route.continue();
    reachedUpload();
    await blockedUpload;
    await route.abort();
  };
  await page.route('**/api/providers/crunchyroll',cancelledUpload);
  await crunchyrollPicker.setInputFiles('__CRUNCHYROLL_CSV__');
  await uploadReached;
  await page.locator('[data-media-action="cancel-upload"]').click();
  releaseUpload();
  await crunchyrollPicker.waitFor({state:'attached'});
  await page.unroute('**/api/providers/crunchyroll',cancelledUpload);
  assert(crunchyrollUploads===1,'cancelled transfer started another upload');
  const generationCreates=[];
  const trackGenerationCreate=request=>{
    if(request.method()==='POST'&&/\/api\/providers\/(netflix|prime-video)\/generations$/.test(request.url()))generationCreates.push(request.url());
  };
  page.on('request',trackGenerationCreate);
  for(const otherFile of ['__PRIME_ZIP__']){
    await crunchyrollPicker.setInputFiles(otherFile);
    await importError.waitFor({timeout:5000});
    assert(await crunchyrollPicker.getAttribute('accept')==='.csv,text/csv','Crunchyroll picker offers files from other providers');
  }
  await selectMalformedCrunchyroll();
  await importError.waitFor();
  assert(generationCreates.length===0&&crunchyrollUploads===2,'a malformed Crunchyroll upload retried or created another provider generation');
  page.off('request',trackGenerationCreate);
  await crunchyrollPicker.setInputFiles('__CRUNCHYROLL_CSV__');
  await workspace.getByText('Imported · Crunchyroll',{exact:true}).waitFor();
  await page.route('**/api/providers/crunchyroll',async route=>{
    if(route.request().method()==='PUT')await route.fulfill({status:412,contentType:'application/json',body:'{"error":{"code":"precondition_failed"}}'});
    else await route.continue();
  });
  await crunchyrollPicker.setInputFiles('__CRUNCHYROLL_CSV__');
  await workspace.getByRole('alert').filter({hasText:'another tab'}).waitFor();
  assert(crunchyrollUploads===4,'stale replacement retried automatically');
  assert(await workspace.getByText('Imported · Crunchyroll',{exact:true}).isVisible(),'stale replacement lost active history');
  await page.unroute('**/api/providers/crunchyroll');
  page.off('request',trackCrunchyrollUpload);
  phase='Crunchyroll generic review';
  await reviewReplacement('crunchyroll','__GENERIC_CRUNCHYROLL_CSV__',{history_date:'Recorded on',series_or_collection:'Collection name',title:'Item name',crunchyroll_status:'Playback state',format:'Item format',crunchyroll_url:'Watch link'});
  await dashboard();
  await activities(6);
  await page.locator('[data-media-provider="crunchyroll"]').click();
  await activities(4);
  await page.getByText('About this report',{exact:true}).click();
  const about=await page.locator('.media-about').innerText();
  assert(about.includes('Crunchyroll history')&&about.includes('Prime playback records with zero or unknown duration'),'report notes misstate activity with unknown duration');
  assert(!await page.locator('[data-media-kpi="watch-time"]').isVisible(),'Crunchyroll acquired invented watch time');
  await chooseView('history');
  phase='Crunchyroll grouped history';
  const historyTitles=page.locator('[data-media-history-title]');
  const series=page.locator('[data-media-history-title="series"]');
  const movie=page.locator('[data-media-history-title="movie"]');
  assert(await historyTitles.count()===2&&await series.count()===1&&await movie.count()===1,'Crunchyroll episodes and movie rewatches did not group into two titles');
  assert(!await page.getByText('First Episode',{exact:true}).isVisible(),'episode is visible in collapsed history');
  const childHistory=url=>url.pathname==='/api/viewing-history'&&url.searchParams.has('title_id');
  await page.route(childHistory,route=>route.continue({url:`${route.request().url()}&limit=1`}));
  const seriesSummary=series.locator(':scope > summary');
  await seriesSummary.press('Enter');
  await series.getByRole('cell',{name:'Second Episode',exact:true}).waitFor();
  assert(!await series.getByRole('cell',{name:'First Episode',exact:true}).isVisible(),'episode pagination did not request a bounded page');
  await series.getByRole('button',{name:'Load more',exact:true}).click();
  await series.getByRole('cell',{name:'First Episode',exact:true}).waitFor({timeout:5000});
  await page.unroute(childHistory);
  await seriesSummary.focus();
  const summaryBeforeRefresh=await seriesSummary.elementHandle();
  await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));
  await page.waitForFunction(summary=>!summary.isConnected,summaryBeforeRefresh);
  assert(await seriesSummary.evaluate(summary=>document.activeElement===summary),'automatic refresh lost disclosure focus');
  await movie.locator(':scope > summary').click();
  await movie.locator('.media-records > tbody > tr').nth(1).waitFor();
  assert(await movie.getByRole('columnheader',{name:'Details',exact:true}).isVisible(),'source column is not labeled Details');
  await movie.locator('.media-records details > summary').last().click();
  await movie.getByText('15m left',{exact:true}).waitFor();
  assert(await series.getByRole('cell',{name:'Second Episode',exact:true}).isVisible(),'opening the movie closed the series');
  await page.setViewportSize({width:320,height:900});
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth),'expanded history overflows at 320 pixels');
  await page.setViewportSize({width:1440,height:1000});
  await page.locator('#media-title-filter').fill('First Episode');
  await page.waitForFunction(()=>document.querySelectorAll('[data-media-history-title]').length===1);
  assert(!await series.getByRole('cell',{name:'Second Episode',exact:true}).isVisible(),'title filter kept stale episode entries');
  await seriesSummary.click();
  await series.getByRole('cell',{name:'First Episode',exact:true}).waitFor();
  assert(!await series.getByRole('cell',{name:'Second Episode',exact:true}).isVisible(),'expanded history ignores the episode-name filter');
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
    predicate:request=>request.url().includes('/api/viewing-history?')&&request.url().includes('title_id=')&&request.url().includes('title=First+Episode'),timeout:5000
  });
  const secondEpisodeReport=page.waitForResponse(response=>{
    const url=response.url();
    return url.includes('/api/viewing-history?')&&!url.includes('title_id=')&&url.includes('title=Second+Episode');
  });
  await page.locator('#media-title-filter').fill('Second Episode');
  await cancelledChild;
  await secondEpisodeReport;
  releaseChild();
  await page.unroute(firstEpisodeRequest);
  await page.locator('[data-media-history-title="series"]:not([open])').waitFor();
  await seriesSummary.click();
  await series.getByRole('cell',{name:'Second Episode',exact:true}).waitFor({timeout:5000});
  assert(!await series.getByRole('cell',{name:'First Episode',exact:true}).isVisible(),'obsolete episode request changed the filtered history');
  await page.locator('[data-media-action="clear-filters"]').click();
  await page.waitForFunction(()=>document.querySelectorAll('[data-media-history-title]').length>1);
  await page.locator('[data-media-provider="all"][aria-pressed="true"]').waitFor();
  const crunchyTitle=historyTitles.filter({has:page.locator('summary[id^="media-history-crunchyroll:"]', {hasText:'Series'})}).first();
  const scopedChild=page.waitForRequest(request=>request.url().includes('/api/viewing-history?')&&request.url().includes('title_id='));
  await crunchyTitle.locator(':scope > summary').click();
  assert(/[?&]provider=crunchyroll(?:&|$)/.test((await scopedChild).url()),'provider-specific disclosure requested all source histories');
  await crunchyTitle.locator('.media-records').waitFor();
  await page.locator('[data-media-provider="crunchyroll"]').click();
  await page.waitForFunction(()=>document.querySelectorAll('[data-media-history-title]').length===2);
  const crunchyDownloadPromise=page.waitForEvent('download');
  await page.locator('[data-media-action="export"]').click();
  const crunchyDownload=await crunchyDownloadPromise;
  const crunchyStream=await crunchyDownload.createReadStream();let crunchyCSV='';
  for await(const chunk of crunchyStream)crunchyCSV+=chunk.toString('utf8');
  assert(crunchyCSV.includes('crunchyroll,')&&crunchyCSV.includes('15m left'),'Crunchyroll export lost source evidence');
  phase='YouTube import';
  const youtubePicker=await openImport('youtube','youtube-history','youtube');
  assert(await workspace.locator('#youtube.guide-card').innerText().then(text=>text.includes('JSON')&&text.includes('ZIP')),'YouTube instructions omit the actual input format');
  await youtubePicker.setInputFiles('__PRIME_ZIP__');
  await importError.waitFor({timeout:5000});
  await youtubePicker.setInputFiles('__YOUTUBE_ZIP__');
  await workspace.getByText('Imported · YouTube',{exact:true}).waitFor();
  phase='YouTube generic review';
  await reviewReplacement('youtube','__GENERIC_YOUTUBE_ZIP__',{watch_history:{title:'activity_name',time:'occurred_at',title_url:'activity_link'},search_history:{title:'activity_name',time:'occurred_at'}});
  await workspace.getByText('Imported · YouTube',{exact:true}).waitFor();
  await dashboard();
  phase='YouTube dashboard and deletion';
  await activities(8);
  await page.locator('[data-media-provider="youtube"]').click();
  await activities(2);
  assert(!await page.locator('[data-media-kpi="watch-time"]').isVisible(),'YouTube acquired invented watch time');
  await chooseView('history');
  assert(await historyTitles.count()===2,'YouTube watches and searches were not grouped separately');
  const video=historyTitles.filter({hasText:'Synthetic video'});
  await video.locator(':scope > summary').click();
  await video.locator('.media-records > tbody > tr').nth(1).waitFor();
  const search=historyTitles.filter({hasText:'Synthetic query'});
  await search.locator(':scope > summary').click();
  await search.getByRole('cell',{name:'Searched for Synthetic query',exact:true}).waitFor();
  const youtubeExport=page.waitForResponse(response=>response.url().includes('/api/viewing-history/export?'));
  await page.locator('[data-media-action="export"]').click();
  const contents=await (await youtubeExport).text();
  assert(contents.includes('youtube,activity')&&contents.includes('youtube,search')&&!contents.includes('crunchyroll,'),'YouTube export lost search or viewing records or ignored its filter');
  await workspace.locator('.back-link').click();
  await page.locator('.catalog .page-heading a[href="#app/viewing-history"]').click();
  await activities(8);
  await page.locator('[data-media-action="manage-files"]').click();
  for(const provider of ['crunchyroll','youtube']){
    const deletion=page.waitForResponse(response=>response.url().endsWith(`/api/providers/${provider}`)&&response.request().method()==='DELETE');
    await page.locator(`[data-media-action="delete-${provider}"]`).click();
    await page.locator('[data-media-confirm="true"]').click();
    assert((await deletion).status()===204,`${provider} deletion failed`);
    await page.locator(`[data-media-action="delete-${provider}"]`).waitFor({state:'detached'});
  }
  await activities(2);
  assert(errors.length===0,errors.join('; '));
  return 'media-browser-contract-complete';
  } catch (failure) {
    const notices = await page.locator('.media-workspace [role="alert"]').allTextContents();
    const states = await Promise.all(['netflix','prime-video','crunchyroll','youtube'].map(async provider => {
      const response=await page.request.get(`${baseURL}/api/providers/${provider}`);
      const value=await response.json();
      return [provider, response.status(), value.active_generation?.state ?? value.active_generation?.record_count ?? null, value.building_generation?.state ?? null];
    }));
    throw new Error(`${phase} at ${page.url()}: ${failure.stack}; notices: ${notices.join(' | ')}; provider states: ${JSON.stringify(states)}; page errors: ${errors.join('; ')}`);
  }
}
