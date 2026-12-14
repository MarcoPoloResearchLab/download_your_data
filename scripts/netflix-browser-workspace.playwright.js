async page => {
  const baseURL='__BASE_URL__';
  let phase='initial import';
  try {
  const assert=(condition,message)=>{if(!condition)throw new Error(message);};
  const errors=[];page.on('pageerror',error=>errors.push(error.message));
  await page.context().addCookies([{name:'__SESSION_COOKIE__',value:'__SESSION_TOKEN__',url:baseURL,httpOnly:true,sameSite:'Lax'}]);
  await page.setViewportSize({width:1280,height:1000});
  await page.goto(`${baseURL}/#app/viewing-history?import=netflix`,{waitUntil:'domcontentloaded'});
  await page.waitForFunction(()=>window.MPRUI?.testing);
  await page.locator('.workspace-gate').waitFor();
  await page.locator('#app-header[data-mpr-auth-status="unauthenticated"]').waitFor();
  await page.evaluate(()=>window.MPRUI.testing.authenticate(document.querySelector('#app-header'),{user_id:'browser-netflix-user',user_email:'browser@example.invalid',user_display_name:'Browser Contract',user_avatar_url:'https://lh3.googleusercontent.com/a/browser-contract',display:'Browser Contract',avatar_url:'https://lh3.googleusercontent.com/a/browser-contract'}));
  await page.locator('.media-workspace').waitFor();
  const picker = page.locator('#media-files');
  const uploadButton = page.locator('[data-media-import="netflix"]');
  await uploadButton.waitFor();
  assert(await uploadButton.textContent()==='Upload CSV','Netflix upload action has no clear file action');
  assert(await page.locator('.media-upload').count()===0,'standalone upload panel remains');
  assert(await uploadButton.evaluate(button=>Boolean(button.compareDocumentPosition(document.querySelector('.media-import-actions a'))&Node.DOCUMENT_POSITION_FOLLOWING)),'upload action follows the dashboard link');
  await page.setViewportSize({width:320,height:800});
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth),'platform import header overflows at 320 pixels');
  await page.setViewportSize({width:1280,height:1000});
  const alert = page.locator('.media-workspace [role="alert"]');
  const selectCSV = csv => picker.evaluate((input, csv) => {
    const transfer = new DataTransfer();
    transfer.items.add(new File([csv], 'viewing-activity.csv', {type:'text/csv'}));
    input.files = transfer.files;
    input.dispatchEvent(new Event('change', {bubbles:true}));
  }, csv);
  await selectCSV('Unusable\nSynthetic Film\n');
  await alert.filter({hasText:'The CSV needs separate columns for the viewing date and a title or series name.'})
    .waitFor({timeout:5000}).catch(async failure => {
      throw new Error(`${failure.message}; alert shown: ${await alert.allTextContents()}`);
    });
  const unfamiliarCSV='Program,ReleaseDate,Watched on,Series\nSynthetic Film,1/1/24,1/1/26,Synthetic Film\n,1/1/24,1/2/26,Unknown\nSynthetic Series: Season 1: First,1/1/24,1/2/26,Synthetic Series\nSynthetic Series: Season 1: Second,1/1/24,2/2/26,Synthetic Series\n,1/1/24,2/3/26,Another Film\n';
  phase='mapping review arrives after provider status';
  const reviewsURL=`${baseURL}/api/import-reviews?provider=netflix`;
  const providerURL=`${baseURL}/api/providers/netflix`;
  const priorReviews=await (await page.request.get(reviewsURL)).json();
  assert(priorReviews.reviews.length===0,'unexpected review before upload');
  await page.route(reviewsURL, route=>route.fulfill({json:priorReviews}), {times:1});
  await page.route(providerURL, async route=>{
    for(let attempt=0;attempt<100;attempt++){
      const response=await route.fetch();
      if((await response.json()).building_generation?.state==='awaiting_mapping'){
        await route.fulfill({response});
        return;
      }
      await response.dispose();
      await new Promise(resolve=>setTimeout(resolve,20));
    }
    throw new Error('expected Netflix to pause for mapping');
  }, {times:1});
  await selectCSV(unfamiliarCSV);
  const mappingPanel=page.locator('.media-column-mapping');
  await mappingPanel.waitFor({timeout:5000}).catch(async failure=>{
    const snapshot=await (await page.request.get(`${baseURL}/api/providers/netflix`)).json();
    throw new Error(`${failure.message}; errors=${errors.join(' | ')}; building=${snapshot.building_generation?.state}; failure=${snapshot.latest_failed_generation?.failure?.code}; content=${await page.locator('main').innerText()}`);
  });
  assert(await picker.count()===0,'column review kept a competing file picker');
  assert(await uploadButton.count()===0,'column review kept a competing upload button');
  assert(!await mappingPanel.innerText().then(text=>text.includes('Synthetic Film')),'mapping preview exposed a source row');
  phase='restoring pending review';
  await page.reload({waitUntil:'domcontentloaded'});
  await page.waitForFunction(()=>window.MPRUI?.testing);
  await page.locator('.workspace-gate').waitFor();
  await page.locator('#app-header[data-mpr-auth-status="unauthenticated"]').waitFor();
  await page.evaluate(()=>window.MPRUI.testing.authenticate(document.querySelector('#app-header'),{user_id:'browser-netflix-user',user_email:'browser@example.invalid',display:'Browser Contract'}));
  await mappingPanel.waitFor({timeout:5000});
  await page.locator('[data-media-mapping-field="title"]').selectOption('0');
  await page.locator('[data-media-mapping-field="date"]').selectOption('2');
  await page.locator('[data-media-mapping-field="base_title"]').selectOption('3');
  assert(await page.locator('[data-media-mapping-action="confirm"]').isEnabled(),'valid column mapping could not be confirmed');
  const suggest=page.locator('[data-media-mapping-action="suggest"]');
  if(await suggest.count()){
    assert(await mappingPanel.innerText().then(text=>text.includes('column names and aggregate counts')&&text.includes('LLM Proxy')),'Jev suggestion lacks the data disclosure');
    assert(!await suggest.isEnabled(),'field names could be sent before confirmation');
    await mappingPanel.locator('[data-media-mapping-consent]').click();
    assert(await suggest.isEnabled(),'confirming field names did not enable suggestions');
    await suggest.click();
    await mappingPanel.getByRole('alert').waitFor({timeout:5000});
    assert(await suggest.evaluate(button=>document.activeElement===button),'suggestion failure lost keyboard focus');
    assert(await page.locator('[data-media-mapping-field="date"]').inputValue()==='2','failed suggestions discarded the manual date selection');
    const suggested=page.waitForResponse(response=>response.url().endsWith('/mapping-suggestions'));
    await suggest.click();
    assert((await suggested).status()===200,'synthetic Jev suggestion failed');
    await page.waitForFunction(()=>document.querySelector('[data-media-mapping-field="date"]')?.value==='2'&&!document.querySelector('[data-media-mapping-field="date"]')?.disabled);
    const snapshot=await (await page.request.get(`${baseURL}/api/providers/netflix`)).json();
    assert(snapshot.building_generation?.state==='awaiting_mapping','suggestion automatically confirmed the import');
    await page.locator('[data-media-mapping-field="title"]').selectOption('');
    assert(await page.locator('[data-media-mapping-field="title"]').inputValue()==='','suggested title column could not be edited');
  }
  await page.locator('[data-media-mapping-action="cancel"]').click();
  await page.locator('[data-media-import="netflix"]').waitFor();
  await selectCSV('Title,Date\nSynthetic Film,13/28/26\n');
  await alert.filter({hasText:'Check row 2 of the Netflix CSV, then select the corrected file.'}).waitFor({timeout:5000});
  assert(await page.locator('[data-media-action="cancel-netflix"]').count() === 0, 'finished failure still offers cancellation');
  await picker.evaluate(input=>{
    const nativeClick=input.click;
    input.click=()=>{input.dataset.keyboardActivated='true';input.click=nativeClick;};
  });
  await uploadButton.press('Enter');
  assert(await picker.getAttribute('data-keyboard-activated')==='true','keyboard upload did not activate its file picker');
  assert(await picker.getAttribute('multiple')===null,'platform import permits multiple simultaneous source files');
  await picker.setInputFiles('__VIEWING_CSV__');
  await page.locator('[data-media-action="cancel-netflix"]').waitFor();
  const importSummary = 'Imported activities (4). Excluded rows with no title (1).';
  await page.locator('.media-import-status').filter({hasText:importSummary}).waitFor();
  await page.locator('a[href="#app/viewing-history"]').click();
  // The first deterministic title request blocks until cancellation.
  await page.waitForFunction(()=>document.querySelector('[data-media-kpi="activities"]')?.textContent==='4');
  await page.locator('[data-media-action="cancel-netflix"]').click();
  await page.locator('.media-processing').waitFor({state:'detached'});
  await page.locator('[data-media-action="retry-analysis"]').click();
  await page.locator('[role="alert"]').waitFor();await page.locator('.media-processing').waitFor({state:'detached'});
  assert(await page.locator('[data-media-kpi="activities"]').innerText()==='4','failed replacement discarded the active history');
  await page.locator('[data-media-action="retry-analysis"]').click();
  await page.locator('[data-media-chart="genres"] .bar-row').first().waitFor();await page.locator('.media-processing').waitFor({state:'detached'});
  assert(await page.locator('[data-media-chart]').count()===6,'Netflix analysis does not use the approved dashboard');
  assert(await page.locator('dialog[open]').count()===0,'analysis opened a setup dialog');
  const reportResponse = await page.request.get(`${baseURL}/api/viewing-history?provider=netflix`);
  assert(reportResponse.ok(), 'Netflix report could not be read after title analysis');
  const report = await reportResponse.json();
  const firstEpisode = report.records.find(record => record.raw_title === 'Synthetic Series: Season 1: First');
  assert(firstEpisode?.source.row === 4, 'title analysis changed the original CSV row');
  const promise=page.waitForEvent('download');await page.locator('[data-media-action="export"]').click();const download=await promise;const stream=await download.createReadStream();let csv='';for await(const chunk of stream)csv+=chunk.toString('utf8');assert(csv.includes('Synthetic Film')&&csv.includes('netflix,activity'),'CSV lost source evidence');
  await page.locator('[data-language="es"]').click();await page.waitForFunction(()=>document.documentElement.lang==='es');
  await page.evaluate(()=>{location.hash='#app/viewing-history?import=netflix';});
  await page.locator('[data-media-import="netflix"]').waitFor();
  const spanishSummary = page.locator('.media-import-status')
    .filter({hasText:'Actividades importadas (4). Filas excluidas por falta de título (1).'});
  await spanishSummary.waitFor();
  await selectCSV('Title,Date,BaseTitle\n,1/2/26,Unknown\n');
  await alert.filter({hasText:'No se pudo importar el archivo.'}).waitFor();
  assert(await spanishSummary.isVisible(), 'an import with no titles replaced active history');
  phase='replacement column review';
  await selectCSV(unfamiliarCSV);
  await mappingPanel.waitFor({timeout:5000});
  await page.locator('[data-media-mapping-field="title"]').selectOption('0');
  await page.locator('[data-media-mapping-field="date"]').selectOption('2');
  await page.locator('[data-media-mapping-field="base_title"]').selectOption('3');
  await page.locator('[data-language="en"]').click();
  assert(await page.locator('[data-media-mapping-field="date"]').inputValue()==='2','a redraw discarded the selected viewing-date column');
  await page.locator('[data-language="es"]').click();
  const mapped=page.waitForResponse(response=>response.url().endsWith('/column-mapping')&&response.request().method()==='PUT');
  await page.locator('[data-media-mapping-action="confirm"]').click();
  assert((await mapped).status()===202,'confirmed column mapping was rejected');
  await page.locator('.media-processing').waitFor({state:'detached'});
  await page.locator('a[href="#app/viewing-history"]').click();
  await page.locator('[data-media-kpi="activities"]').waitFor();
  assert(await page.locator('[data-media-kpi="activities"]').innerText()==='4','replacement duplicated activities');
  await page.locator('[data-language="en"]').click();await page.waitForFunction(()=>document.documentElement.lang==='en');
  await page.setViewportSize({width:320,height:800});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth),'Netflix dashboard overflows at 320px');
  await page.locator('[data-media-view="history"]').focus();await page.keyboard.press('ArrowLeft');assert(await page.locator('[data-media-view="overview"]').getAttribute('aria-selected')==='true','keyboard tabs failed');
  await page.locator('[data-media-action="manage-files"]').click();await page.locator('[data-media-action="delete-netflix"]').click();await page.locator('dialog[open]').waitFor();await page.keyboard.press('Escape');assert(await page.locator('[data-media-kpi="activities"]').innerText()==='4','dismissed deletion removed data');
  await page.locator('[data-media-action="delete-netflix"]').click();await page.evaluate(()=>{location.hash='#catalog';});await page.locator('.catalog').waitFor();assert(await page.locator('dialog').count()===0,'route cleanup retained a private dialog');
  await page.evaluate(()=>{location.hash='#app/viewing-history';});await page.locator('.media-workspace').waitFor();await page.locator('[data-media-action="manage-files"]').click();await page.locator('[data-media-action="delete-netflix"]').click();await page.locator('[data-media-confirm="true"]').click();await page.locator('[data-media-chart]').first().waitFor({state:'detached'});
  assert(await page.locator('[data-media-chart]').count()===0,'provider deletion retained charts');
  assert(errors.length===0,errors.join('; '));
  return 'netflix-browser-contract-complete';
  } catch (failure) {
    throw new Error(`${phase}: ${failure.stack}; page=${await page.locator('main').innerText()}`);
  }
}
