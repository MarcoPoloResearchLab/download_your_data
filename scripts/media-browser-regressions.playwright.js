async page => {
  const baseURL='__BASE_URL__',scenario='__REGRESSION__';
  const errors=[];page.on('pageerror',error=>errors.push(error.message));
  const assert=(condition,message)=>{if(!condition)throw new Error(message);};
  const activities=expected=>page.waitForFunction(expected=>document.querySelector('[data-media-kpi="activities"]')?.textContent===String(expected),expected).catch(async failure=>{throw new Error(`Expected ${expected} activities: ${await page.locator('.media-workspace').innerText()}`);});
  const openImport=async provider=>{
    await page.evaluate(provider=>{location.hash=`#app/viewing-history?import=${provider}`;},provider);
    await page.locator(`[data-media-import="${provider}"]`).waitFor();
  };
  const openDashboard=async()=>{
    await page.evaluate(()=>{location.hash='#app/viewing-history';});
    await page.locator('.media-workspace .media-filters').waitFor().catch(async failure=>{
      throw new Error(`${failure.message}; dashboard errors=${errors.join(' | ')}; content=${await page.locator('main').innerText()}`);
    });
  };
  const waitForActive=async(provider,level)=>{
    const deadline=Date.now()+10000;
    while(Date.now()<deadline){
      const response=await page.request.get(`${baseURL}/api/providers/${provider}`);
      const active=(await response.json()).active_generation;
      if(response.ok()&&active&&(!level||active.analysis_level===level))return;
      await page.waitForTimeout(25);
    }
    throw new Error(`${provider} did not activate the expected import`);
  };
  const profile = {user_id:'browser-media-user', user_email:'browser@example.invalid', display:'Media contract'};
  const sessionURL = `${baseURL}/auth/session`;
  await page.route(sessionURL, route => route.fulfill({json:profile}));
  await page.route(`${baseURL}/auth/google`, route => route.fulfill({json:profile}));
  await page.context().addCookies([{name:'__SESSION_COOKIE__',value:'__SESSION_TOKEN__',url:baseURL,httpOnly:true,sameSite:'Lax'}]);
  await page.goto(`${baseURL}/#app/viewing-history?import=prime-video`,{waitUntil:'domcontentloaded'});
  await page.locator('[data-fixture-google]').click();
  await page.locator('.media-workspace').waitFor();
  if(scenario==='analysis-start-failure'||scenario==='selection-failure'){
    if(scenario==='analysis-start-failure')await page.route(`${baseURL}/api/providers/netflix/generations`,route=>route.request().method()==='POST'&&route.request().postDataJSON().analysis_level==='tmdb'?route.fulfill({status:503,json:{error:{code:'analysis_unavailable'}}}):route.continue());
    else await page.route(`${baseURL}/api/providers/prime-video/generations/*/selection`,route=>route.fulfill({status:503,json:{error:{code:'analysis_unavailable'}}}));
    await page.route(`${baseURL}/api/providers/netflix/generations/*/viewing-activity`,async route=>{
      const response=await route.fetch();
      const deadline=Date.now()+10000;
      while(true){const snapshot=await page.request.get(`${baseURL}/api/providers/netflix`);const state=await snapshot.json();if(state.active_generation?.state==='ready')break;assert(Date.now()<deadline,'raw Netflix fixture did not activate');}
      await route.fulfill({response});
    });
    await page.evaluate(async baseURL=>{const response=await fetch(`${baseURL}/fixture/release-enrichment`);if(!response.ok)throw new Error('fixture release failed');},baseURL);
    const failedProvider=scenario==='selection-failure'?'prime-video':'netflix';
    const completedProvider=scenario==='selection-failure'?'netflix':'prime-video';
    await openImport(failedProvider);
    await page.locator('#media-files').setInputFiles(failedProvider==='netflix'?'__VIEWING_CSV__':'__PRIME_ZIP__');
    await page.locator('.media-workspace [role="alert"]').waitFor();
    await openImport(completedProvider);
    await page.locator('#media-files').setInputFiles(completedProvider==='netflix'?'__VIEWING_CSV__':'__PRIME_ZIP__');
    await waitForActive(completedProvider,'tmdb');
    await page.locator('.media-import-status').waitFor();
    await page.locator('.media-processing').waitFor({state:'detached'});
    assert(await page.locator('.media-workspace [role="alert"]').count()===0,'one platform failure leaked into another platform import');
    await openDashboard();
    await activities(scenario==='selection-failure'?1:121);
    assert(await page.locator('[data-media-chart="genres"] .bar-value').innerText()==='1','one service failure blocked independent title analysis');
    assert(await page.locator('.media-workspace [role="alert"]').count()===1,'analysis failure is not visible');
    if(scenario==='selection-failure')assert(await page.locator('[data-media-action="cancel-prime-video"]').isVisible(),'Prime cancellation disappeared after selection failure');
    assert(errors.length===0,errors.join('; '));return 'media-browser-contract-complete';
  }
  if(scenario==='upload-recovery'){
    let reject=true;await page.route(`${baseURL}/api/providers/prime-video/generations/*/archive`,route=>{if(reject){reject=false;return route.fulfill({status:413,json:{error:{code:'upload_too_large'}}});}return route.continue();});
    await page.locator('#media-files').setInputFiles('__PRIME_ZIP__');await page.locator('[role="alert"]').waitFor();
    await page.locator('[data-media-action="cancel-prime-video"]').click();await page.locator('.media-processing').waitFor({state:'detached'});
  }
  await openImport('prime-video');await page.locator('#media-files').setInputFiles('__PRIME_ZIP__');
  await waitForActive('prime-video');await page.locator('.media-import-status').waitFor();await openDashboard();await activities(120);
  const release=()=>page.evaluate(async baseURL=>{const response=await fetch(`${baseURL}/fixture/release-enrichment`);if(!response.ok)throw new Error('fixture release failed');},baseURL);
  if(scenario==='cancel-upload'){
    await release();
    await page.locator('.media-processing').waitFor({state:'detached'});
    const primeURL=`${baseURL}/api/providers/prime-video`;
    const snapshot=async()=>((await page.request.get(primeURL)).json());
    const active=(await snapshot()).active_generation.id;
    for(const cancelDuring of ['archive','create']){
      const endpoint=cancelDuring==='archive'?`${primeURL}/generations/*/archive`:`${primeURL}/generations`;
      let releaseUpload, reachedUpload;
      const unblock=new Promise(resolve=>{releaseUpload=resolve;});
      const reached=new Promise(resolve=>{reachedUpload=resolve;});
      await page.route(endpoint, async route=>{
        if(cancelDuring==='create'){
          const response=await route.fetch();
          reachedUpload((await response.json()).generation.id);
          await unblock;
          await route.fulfill({response});
        }else{
          reachedUpload(route.request().url().split('/').at(-2));
          await unblock;
          await route.abort();
        }
      });
      await openImport('prime-video');
      await page.locator('#media-files').setInputFiles('__PRIME_ZIP__');
      const id=await reached;
      const deleted=page.waitForResponse(response=>response.url()===`${primeURL}/generations/${id}`&&response.request().method()==='DELETE',{timeout:5000});
      await page.locator('[data-media-action="cancel-upload"]').click();
      releaseUpload();
      assert((await deleted).status()===204,`cancel during ${cancelDuring} did not clear the pending generation`);
      await page.unroute(endpoint);
      await page.locator('.media-processing').waitFor({state:'detached'});
      const current=await snapshot();
      assert(!current.building_generation&&current.active_generation.id===active,`cancel during ${cancelDuring} changed the active history or left a generation pending`);
    }
    const accepted=page.waitForResponse(response=>response.url().startsWith(`${primeURL}/generations/`)&&response.url().endsWith('/archive')&&response.request().method()==='PUT');
    await openImport('prime-video');
    await page.locator('#media-files').setInputFiles('__PRIME_ZIP__');
    assert((await accepted).status()===200,'a new transfer is blocked after cancellation');
  }else if(scenario==='crunchyroll-refresh'){
    await release();
    await page.locator('.media-processing').waitFor({state:'detached'});
    const capabilities=await (await page.request.get(`${baseURL}/api/capabilities`)).json();
    const crunchyrollURL=`${baseURL}/api/providers/crunchyroll`;
    const header='history_date,series_or_collection,title,crunchyroll_status,format,crunchyroll_url\n';
    const first='2026-02-03,Synthetic Collection,Synthetic Special,Watched,Theatrical special,https://www.crunchyroll.com/watch/G00000001\n';
    const second='2026-02-04,Synthetic Collection,Synthetic Movie,Watched,Movie,https://www.crunchyroll.com/watch/G00000002\n';
    const replace=async (revision,data)=>{
      const response=await page.request.put(crunchyrollURL,{data,headers:{Origin:baseURL,'X-CSRF-Token':capabilities.csrf_token,'If-Match':JSON.stringify(revision),'Content-Type':'text/csv'}});
      assert(response.status()===200,'out-of-band Crunchyroll replacement failed');
      return (await response.json()).revision;
    };
    const revision=await replace('empty',header+first);
    await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));
    await activities(121);
    await page.context().setOffline(true);
    await replace(revision,header+first+second);
    await page.context().setOffline(false);
    await activities(122);
    await page.locator('[data-media-action="manage-files"]').click();
    await page.locator('[data-media-action="delete-crunchyroll"]').click();
    await page.locator('[data-media-confirm="true"]').click();
    await activities(120);
    assert((await (await page.request.get(crunchyrollURL)).json()).revision==='empty','deletion after reconnect used a stale revision');
  }else if(scenario==='crunchyroll-unavailable'){
    await release();
    await page.locator('.media-processing').waitFor({state:'detached'});
    const corrupt=route=>route.fulfill({status:500,json:{error:{code:'invalid_persistence'}}});
    await page.route(`${baseURL}/api/providers/crunchyroll`,corrupt);
    await page.route(`${baseURL}/api/viewing-history?*`,route=>{
      const provider=route.request().url().match(/[?&]provider=([^&]+)/)?.[1];
      return !provider||provider==='all'||provider==='crunchyroll'?corrupt(route):route.continue();
    });
    const responses = [];
    page.on('response', response => {
      const path = response.url().slice(baseURL.length).split('?')[0];
      if (['/auth/session', '/api/providers/crunchyroll', '/api/capabilities'].includes(path))
        responses.push(`${path} ${response.status()}`);
    });
    await Promise.all([
      page.waitForResponse(response => response.url() === sessionURL && response.ok(), {timeout:10000}),
      page.reload({waitUntil:'domcontentloaded'})
    ]);
    await page.getByText('Crunchyroll history is unavailable.',{exact:true}).waitFor({timeout:5000}).catch(async failure=>{
      throw new Error(`${failure.message}; responses=${responses.join(' | ')}; errors=${errors.join(' | ')}; content=${await page.locator('main').innerText()}`);
    });
    await page.locator('[data-media-provider="prime-video"]').click();
    await activities(120);
    const exported=page.waitForResponse(response=>response.url().includes('/api/viewing-history/export?'));
    await page.locator('[data-media-action="export"]').click();
    const csv=await exported;
    assert(csv.status()===200&&(await csv.text()).includes('prime-video,playback'),'Crunchyroll failure blocked Prime CSV export');
    assert(await page.getByText('Crunchyroll history is unavailable.',{exact:true}).isVisible(),'Crunchyroll failure disappeared from the workspace');
  }else if(scenario==='chart-inspection'){
    await release();await page.locator('.media-processing').waitFor({state:'detached'});
    const inspect=async(name,fraction)=>{
      await page.mouse.move(0,0);
      const chart=page.locator(`[data-media-chart="${name}"]`);
      await chart.locator('.media-plot').scrollIntoViewIfNeeded();
      await page.waitForFunction(name=>{const svg=document.querySelector(`[data-media-chart="${name}"] svg`);return svg&&Math.abs(svg.viewBox.baseVal.width-svg.getBoundingClientRect().width)<1;},name);
      const box=await chart.locator('[data-chart-hit]').boundingBox();assert(box,'chart hit area is absent');
      await chart.locator('[data-chart-hit]').hover({position:{x:box.width*fraction,y:box.height*.9}});
      const tooltip=chart.locator('.media-chart-tooltip');await tooltip.waitFor({state:'visible'});
      return {label:await tooltip.locator('strong').innerText(),values:await tooltip.locator('div > span:last-child').allTextContents()};
    };
    for(const width of [1440,320]){
      await page.setViewportSize({width,height:900});
      const month=await inspect('monthly',.26);assert(month.label==='Feb'&&month.values.join(',')==='0,117',`line inspection changed at ${width}: ${JSON.stringify(month)}`);
      for(const sample of [{position:.11,day:'Mon',count:'1'},{position:.26,day:'Tue',count:'2'},{position:.99,day:'Sun',count:'0'}]){
        const weekday=await inspect('weekday-genres',sample.position);
        assert(weekday.label===sample.day&&weekday.values.join(',')===sample.count,`weekday inspection differs at ${width}: expected ${sample.day} ${sample.count}, got ${JSON.stringify(weekday)}`);
      }
    }
  }else if(scenario==='drafts'){
    await page.locator('#media-title-filter').fill('Synthetic Title');await activities(119);
    await page.locator('.media-more summary').click();await page.locator('#media-timezone').fill('America/Los_Angeles');
    await page.locator('[data-media-view="history"]').click();await page.locator('[data-media-view="overview"]').click();
    await release();await page.locator('.media-processing').waitFor({state:'detached'});
    assert(await page.locator('#media-title-filter').inputValue()==='Synthetic Title','title filter lost during automatic update');
    assert(await page.locator('#media-timezone').inputValue()==='America/Los_Angeles','timezone lost during automatic update');
    await page.locator('#media-title-filter').fill('Synthetic Title 01');await activities(10);
    assert(await page.locator('#media-title-filter').evaluate(node=>node===document.activeElement),'filter redraw lost keyboard focus');
  }else if(scenario==='pagination'){
    await page.locator('[data-media-view="history"]').click();assert(await page.locator('[data-media-history-title]').count()===100,'first page incomplete');
    await page.locator('[data-media-action="next"]').click();await page.waitForFunction(()=>document.querySelectorAll('[data-media-history-title]').length===20);
    await release();await page.locator('.media-processing').waitFor({state:'detached'});await page.waitForFunction(()=>document.querySelectorAll('[data-media-history-title]').length===100);
    await page.locator('[data-media-view="overview"]').click();await activities(120);
    assert(await page.locator('[data-media-chart="media-types"]').innerText().then(text=>text.includes('120')),'chart totals use the page size');
  }else if(scenario==='charts'){
    await release();await page.locator('.media-processing').waitFor({state:'detached'});
    const monthly=await page.locator('[data-media-chart="monthly"] .chart-data tbody tr').evaluateAll(rows=>rows.map(row=>Array.from(row.querySelectorAll('td')).reduce((sum,cell)=>sum+Number(cell.textContent),0)));assert(monthly.join(',')==='40,0,80','monthly chart lost activity counts or a zero-activity month');
    await page.locator('.media-more summary').click();await page.locator('#media-start').fill('2026-01-01');await page.locator('#media-end').fill('2026-01-31');await activities(40);
    assert(await page.locator('[data-media-chart="monthly"] svg desc').textContent().then(text=>!text.includes('Mar')),'monthly graph ignores date filter');
    await page.locator('#media-type').selectOption('movie');await activities(1);
    assert(await page.locator('[data-media-chart="genres"] .bar-value').innerText()==='1','genre counts ignore content filter');
    await page.locator('[data-media-action="clear-filters"]').click();await activities(120);
    await page.locator('#media-title-filter').fill('No matching title');await activities(0);
    assert(await page.locator('[data-media-chart] .empty-copy').count()===6,'empty charts retain values');
    await page.locator('#media-title-filter').fill('');await activities(120);
    await page.setViewportSize({width:320,height:800});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth),'chart page overflows');
    await page.screenshot({path:'__SCREENSHOT_ROOT__/f024-charts-narrow.png',fullPage:true});
  }else await release();
  assert(errors.length===0,errors.join('; '));
  return 'media-browser-contract-complete';
}
