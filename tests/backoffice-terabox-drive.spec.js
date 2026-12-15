const {test,expect}=require('@playwright/test');
const office=process.env.E2E_BACKOFFICE_URL||'http://localhost:5184';

test('TeraBox workspace lists both accounts, renames and copies selected folders',async({page})=>{
 const calls=[];let jobPolls=0,jobsState=[],deleted=false,staleReads=1;
 await page.route('**/api/**',route=>{
  const request=route.request(),path=new URL(request.url()).pathname,body=request.postData()?request.postDataJSON():null;
  if(path==='/api/admin/session')return route.fulfill({json:{token:'test-session'}});
  if(path==='/api/admin/status')return route.fulfill({json:{authenticated:true}});
  if(path==='/api/admin/ingestion')return route.fulfill({json:{}});
  if(path==='/api/sets')return route.fulfill({json:{items:[],total:0}});
  if(path==='/api/facets')return route.fulfill({json:{total:0,ready:0,complete:0,groups:[],sources:[]}});
  if(path==='/api/admin/terabox/accounts')return route.fulfill({json:{accounts:[{id:1,label:'First',root:'/A',configured:true},{id:2,label:'Second',root:'/B',configured:true},{id:3,label:'Third',root:'/C',configured:true}]}});
  if(path==='/api/admin/terabox/names'){calls.push({path,body});const id=body.accountId;const entries=[{fileId:id*11,name:`Album ${' ABC'[id]}`,path:`/${' ABC'[id]}/Album ${' ABC'[id]}`,isDir:true,modifiedAt:'2026-12-07T00:00:00Z',...(id<3?{fileCount:id===1?1556:20}:{})}];if(id===2)entries.push({fileId:23,name:'Album A',path:'/B/Album A',isDir:true,fileCount:1556});const stale=id===1&&deleted&&staleReads-- > 0;return route.fulfill({json:{accountId:id,root:['','/A','/B','/C'][id],entries:id===1&&deleted&&!stale?[]:entries,complete:true,scanned:entries.length,warnings:[]}});}
  if(path==='/api/admin/terabox/drive/delete'){calls.push({path,body});deleted=true;return route.fulfill({json:{deleted:body.fileIds.length}});}
  if(path.startsWith('/api/admin/terabox/drive/recount/')&&request.method()==='GET')return route.fulfill({json:{accountId:Number(path.split('/').at(-1)),status:'idle',total:0,completed:0,error:''}});
  if(path==='/api/admin/terabox/drive/recount'){calls.push({path,body});return route.fulfill({json:{accountId:body.accountId,status:'running',total:1,completed:0,error:''}});}
  if(path==='/api/admin/terabox/drive/copy-jobs'&&request.method()==='GET'){jobPolls++;return route.fulfill({json:{jobs:jobsState}});}
  if(path==='/api/admin/terabox/drive/copy-jobs/job-1/cancel'){jobsState=[{...jobsState[0],status:'cancelled'}];return route.fulfill({json:jobsState[0]});}
  if(path==='/api/admin/terabox/drive/rename'||path==='/api/admin/terabox/drive/copy-jobs'){calls.push({path,body});if(path.endsWith('copy-jobs'))jobsState=[{id:'job-1',sourceName:'Album A',sourceAccount:1,targetAccount:body.targetAccountId,status:'failed',total:1556,completed:0,error:'TeraBox error 4000020'}];return route.fulfill({json:path.endsWith('copy-jobs')?{id:'job-1',status:'queued'}:{renamed:true}});}
  return route.fulfill({status:404,json:{error:'Unexpected API request'}});
 });
 await page.goto(office);
 await page.getByLabel('Administrator token').fill('test-token');
 await page.getByRole('button',{name:'Open the workspace'}).click();
 await page.getByRole('link',{name:'TeraBox',exact:true}).click();
 await expect(page.getByRole('region',{name:'Folders in account 1'})).toContainText('Album A');
 expect(calls.filter(call=>call.path==='/api/admin/terabox/drive/recount')).toHaveLength(0);
 await expect(page.getByRole('region',{name:'Folders in account 2'})).toContainText('Album B');
 await expect(page.getByRole('region',{name:'Folders in account 1'}).getByLabel('Files in Album A: 1556')).toBeVisible();
 await expect(page.getByLabel('Files in Album B: 20')).toBeVisible();
 await expect(page.getByRole('img',{name:'Account 1 connected'})).toBeVisible();
 await expect(page.getByRole('img',{name:'Account 2 connected'})).toBeVisible();
 await page.getByRole('button',{name:'Delete mode'}).click();
 await expect(page.getByRole('checkbox',{name:'Select Album B in account 2'})).toBeDisabled();
 await page.getByRole('checkbox',{name:'Select Album A in account 1'}).check();
 await expect(page.getByRole('region',{name:'Folders in account 1'}).getByRole('row',{name:/Album A/})).toHaveClass(/delete-highlight/);
 await expect(page.getByRole('region',{name:'Folders in account 2'}).getByRole('row',{name:/Album A/})).toHaveClass(/delete-highlight/);
 await page.getByRole('button',{name:'Delete check'}).click();
 await expect(page.getByRole('dialog')).toContainText('Album A — Found in right table');
 await page.getByRole('dialog').getByRole('button',{name:'Cancel'}).click();
 await page.getByRole('button',{name:'Delete mode'}).click();
 await page.getByRole('checkbox',{name:'Select Album A in account 2'}).check();
 await expect(page.getByRole('region',{name:'Folders in account 1'}).getByRole('row',{name:/Album A/})).toHaveClass(/match-highlight/);
 await expect(page.getByRole('region',{name:'Folders in account 2'}).getByRole('row',{name:/Album A/})).toHaveClass(/match-highlight/);
 await page.getByRole('checkbox',{name:'Select Album A in account 2'}).uncheck();
 expect(await page.getByRole('region',{name:'Folders in account 1'}).evaluate(node=>getComputedStyle(node).overflowY)).toBe('auto');
 expect(await page.getByRole('region',{name:'Folders in account 2'}).evaluate(node=>getComputedStyle(node).overflowY)).toBe('auto');
 await page.getByRole('button',{name:'Rename Album A in account 1'}).click();
 await expect(page.getByRole('region',{name:'Folders in account 1'}).getByLabel('New folder name')).toBeVisible();
 await page.getByLabel('New folder name').fill('Renamed A');
 await page.getByRole('button',{name:'Save name'}).click();
 expect(calls.find(call=>call.path.endsWith('rename')).body).toEqual({accountId:1,fileId:11,name:'Renamed A'});
 await page.getByRole('checkbox',{name:'Select Album A in account 1'}).check();
 await expect(page.getByRole('region',{name:'Folders in account 2'}).getByRole('row',{name:/Album A/})).toHaveClass(/match-highlight/);
 await page.getByRole('button',{name:'Copy gradually to account 2'}).click();
 expect(calls.find(call=>call.path.endsWith('copy-jobs')).body).toEqual({accountId:1,targetAccountId:2,fileId:11});
 await expect(page.getByRole('status')).toContainText('Source folders remain in place');
 await page.getByLabel('Show account on right').selectOption('3');
 await expect(page.getByRole('region',{name:'Folders in account 3'})).toContainText('Album C');
 await expect(page.getByLabel('File count unavailable for Album C')).toBeVisible();
 await page.getByRole('checkbox',{name:'Select Album A in account 1'}).check();
 await page.getByRole('button',{name:'Copy gradually to account 3'}).click();
 expect(calls.filter(call=>call.path.endsWith('copy-jobs')).at(-1).body).toEqual({accountId:1,targetAccountId:3,fileId:11});
 await page.getByLabel('Show account on left').selectOption('3');
 await expect(page.getByRole('region',{name:'Folders in account 3'})).toContainText('Album C');
 await expect(page.getByRole('region',{name:'Folders in account 1'})).toContainText('Album A');
 await expect(page.getByRole('button',{name:'Cancel'})).toBeVisible();
 const stoppedPolls=jobPolls;
 await page.waitForTimeout(3500);
 expect(jobPolls).toBe(stoppedPolls);
 await page.getByRole('button',{name:'Cancel'}).click();
 await expect(page.getByText('Album A · Account 1 → 3 · cancelled')).toBeVisible();
 await page.getByRole('region',{name:'Folders in account 3'}).first().getByText('Album C').waitFor();
 await page.getByRole('button',{name:'Re-count'}).first().click();
 expect(calls.filter(call=>call.path==='/api/admin/terabox/drive/recount').at(-1).body).toEqual({accountId:3});
 jobsState=Array.from({length:20},(_,index)=>({id:`history-${index}`,sourceName:`History ${index}`,sourceAccount:1,targetAccount:2,status:'completed',total:10,completed:10}));
 await page.getByRole('button',{name:'Refresh jobs'}).click();
 const history=page.getByRole('region',{name:'Copy job history'});
 await expect(history.locator('.copy-job')).toHaveCount(20);
 const dimensions=await history.evaluate(node=>({visible:node.clientHeight,total:node.scrollHeight}));
 expect(dimensions.visible).toBeLessThanOrEqual(15*52);
 expect(dimensions.total).toBeGreaterThan(dimensions.visible);
 await page.getByLabel('Show account on left').selectOption('1');
 await page.getByLabel('Show account on right').selectOption('2');
 await page.getByRole('button',{name:'Delete mode'}).click();
 await page.getByRole('checkbox',{name:'Select Album A in account 1'}).check();
 await page.getByRole('button',{name:'Delete check'}).click();
 await page.getByRole('dialog').getByRole('button',{name:'Confirm delete'}).click();
 await expect(page.getByRole('region',{name:'Folders in account 1'})).toContainText('No folders in this root');
 expect(staleReads).toBe(0);
 expect(calls.find(call=>call.path.endsWith('/delete')).body).toEqual({accountId:1,fileIds:[11]});
 await page.getByLabel('Show account on right').selectOption('3');
 await page.reload();
 await expect(page.getByLabel('Show account on left')).toHaveValue('1');
 await expect(page.getByLabel('Show account on right')).toHaveValue('3');
});
