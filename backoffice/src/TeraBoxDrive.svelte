<script>
 import { onMount } from 'svelte';
 import { RefreshCw, Folder, Pencil, ArrowRight, ArrowLeft, Check, X } from '@lucide/svelte';
 let { api, onauth } = $props();
 let accounts=$state([]), panels=$state([{accountId:1,entries:[],selected:[],loading:false,error:'',complete:true,root:'',connection:'checking'},{accountId:2,entries:[],selected:[],loading:false,error:'',complete:true,root:'',connection:'checking'}]);
 let writeStatus=$state({}), renameStatus=$state({});
 let working=$state(false),message=$state(''),error=$state(''),editing=$state(null),newName=$state('');
 const selectedAccount=(id)=>accounts.find(account=>account.id===id);
 const folders=(panel)=>panel.entries.filter(entry=>entry.isDir);
 async function loadAccounts(){try{accounts=(await api('/admin/terabox/accounts')).accounts;const ids=accounts.map(account=>account.id);if(!ids.length){panels[0].accountId=0;panels[1].accountId=0;}else if(!ids.includes(panels[0].accountId)||!ids.includes(panels[1].accountId)){panels[0].accountId=ids[0];panels[1].accountId=ids.find(id=>id!==ids[0])||0;}}catch(e){error=e.message;}}
 async function checkWriteStatus(){await Promise.all(accounts.map(async account=>{try{const result=await api(`/admin/terabox/accounts/${account.id}/status`);writeStatus={...writeStatus,[account.id]:result.ok?result.writeReady:null};renameStatus={...renameStatus,[account.id]:result.ok?result.renameReady:null};}catch{writeStatus={...writeStatus,[account.id]:null};renameStatus={...renameStatus,[account.id]:null};}}));}
 async function refresh(index){
  const panel=panels[index];panel.loading=true;panel.connection='checking';panel.error='';panel.selected=[];
  try{const result=await api('/admin/terabox/names',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({accountId:panel.accountId,days:0})});panel.entries=result.entries;panel.root=result.root;panel.complete=result.complete;panel.error=result.warnings.join(' ');panel.connection='ok';}
  catch(e){panel.error=e.message;panel.entries=[];panel.complete=false;panel.connection='error';}
  finally{panel.loading=false;}
 }
 async function refreshBoth(){await loadAccounts();void checkWriteStatus();for(let i=0;i<2;i++){if(selectedAccount(panels[i].accountId))await refresh(i);else{panels[i].entries=[];panels[i].selected=[];panels[i].root='';panels[i].connection='unknown';}}}
 onMount(refreshBoth);
 async function changeAccount(index,value){const next=Number(value);if(panels[1-index].accountId===next){panels[1-index].accountId=panels[index].accountId;panels[1-index].entries=[];panels[1-index].selected=[];panels[1-index].error='';await refresh(1-index);}panels[index].accountId=next;panels[index].entries=[];panels[index].selected=[];panels[index].error='';if(selectedAccount(next))await refresh(index);}
 function toggle(panel,id,checked){panel.selected=checked?[...panel.selected,id]:panel.selected.filter(value=>value!==id);}
 function beginRename(panel,entry){if(renameStatus[panel.accountId]===false){error=`${selectedAccount(panel.accountId)?.label||'This account'} can list folders but cannot rename yet. Open TeraBox auth and reconnect it with jsToken.`;return;}editing={accountId:panel.accountId,fileId:entry.fileId};newName=entry.name;error='';}
 async function rename(event){event.preventDefault();if(!editing||working)return;working=true;error='';message='';
  try{await api('/admin/terabox/drive/rename',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({...editing,name:newName})});message=`Renamed folder to “${newName}”.`;const accountId=editing.accountId;editing=null;for(let i=0;i<2;i++)if(panels[i].accountId===accountId)await refresh(i);}
  catch(e){error=e.message;}finally{working=false;}
 }
 async function copy(index){const panel=panels[index];if(!panel.selected.length||working)return;if(writeStatus[panels[1-index].accountId]===false){error=`${selectedAccount(panels[1-index].accountId)?.label||'Destination account'} can list folders but cannot receive copies yet. Open TeraBox auth and reconnect it with jsToken.`;return;}working=true;error='';message='';
  try{const result=await api('/admin/terabox/drive/copy',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({accountId:panel.accountId,targetAccountId:panels[1-index].accountId,fileIds:panel.selected})});message=`Copied ${result.copied.length} folder${result.copied.length===1?'':'s'} to ${selectedAccount(result.targetAccount)?.label||`Account ${result.targetAccount}`}. Source folders remain in place.`;await refreshBoth();}
  catch(e){error=e.message;await refreshBoth();}finally{working=false;}
 }
</script>

<div class="drive-page">
 <div class="drive-heading"><div><span class="eyebrow">PRIVATE DRIVE</span><h1>TeraBox<span>.</span></h1><p>Browse both accounts, rename folders, and copy selected folders to the other account.</p></div><div class="drive-actions"><button class="primary secondary" onclick={onauth} disabled={working}>TeraBox auth</button><button class="primary secondary" onclick={refreshBoth} disabled={working||panels.some(panel=>panel.loading)}><RefreshCw size={16}/> Refresh folders</button></div></div>
 {#if error}<div class="alert error" role="alert">{error}{#if error.includes('TeraBox auth')} <button type="button" class="text-btn" onclick={onauth}>Open TeraBox auth</button>{/if}</div>{/if}
 {#if message}<div class="alert success" role="status">{message}</div>{/if}
 {#if editing}<form class="rename-form" onsubmit={rename}><label>Rename folder<input aria-label="New folder name" bind:value={newName} maxlength="255" required disabled={working}/></label><button class="primary" disabled={working}>Save name</button><button type="button" class="primary secondary" onclick={()=>editing=null} disabled={working} aria-label="Cancel rename"><X size={16}/></button></form>{/if}
 <div class="drive-columns">
  {#each panels as panel,index}
   <section class="drive-panel" aria-label={`TeraBox account ${index+1}`}>
    <div class="panel-head"><div><span class="section-number">ACCOUNT {panel.accountId||'—'}</span><h2><span class="connection-dot" class:connected={panel.connection==='ok'&&writeStatus[panel.accountId]!==false} class:readonly={panel.connection==='ok'&&writeStatus[panel.accountId]===false} class:failed={panel.connection==='error'} role="img" aria-label={`Account ${panel.accountId} ${panel.connection==='ok'?(writeStatus[panel.accountId]===false?'connected with limited actions':'connected'):panel.connection==='error'?'connection failed':'checking'}`}></span>{selectedAccount(panel.accountId)?.label||'Not connected'}</h2></div><button class="icon-btn" onclick={()=>refresh(index)} disabled={working||panel.loading||!selectedAccount(panel.accountId)} aria-label={`Refresh account ${panel.accountId}`}><RefreshCw size={17} class={panel.loading?'spin':''}/></button></div>
    {#if panel.connection==='ok'&&writeStatus[panel.accountId]===false}<p class="drive-readonly">Folder listing works. Rename and copy need jsToken.</p>{/if}
    <label class="account-select">Show account<select aria-label={`Show account on ${index===0?'left':'right'}`} value={panel.accountId} onchange={event=>changeAccount(index,event.currentTarget.value)} disabled={working||panel.loading}>{#if panel.accountId===0}<option value={0}>{accounts.length?'Connect another account':'No account connected'}</option>{/if}{#each accounts as account}<option value={account.id}>Account {account.id} — {account.label}</option>{/each}</select></label>
    <p class="drive-root">Root: <code>{panel.root||selectedAccount(panel.accountId)?.root||'Connect account first'}</code></p>
    {#if panel.error}<p class="alert error" role="alert">{panel.error}</p>{/if}
    <div class="folder-scroll" role="region" aria-label={`Folders in account ${panel.accountId}`}>
     <table><thead><tr><th><span class="sr-only">Select</span></th><th>FOLDER</th><th>MODIFIED</th><th><span class="sr-only">Actions</span></th></tr></thead><tbody>
      {#if panel.loading}<tr><td colspan="4" class="table-status">Reading folders…</td></tr>
      {:else if !selectedAccount(panel.accountId)}<tr><td colspan="4" class="table-status">Connect this account in TeraBox auth.</td></tr>
      {:else if !folders(panel).length}<tr><td colspan="4" class="table-status">No folders in this root.</td></tr>
      {:else}{#each folders(panel) as entry (entry.fileId)}<tr><td><input type="checkbox" aria-label={`Select ${entry.name} in account ${panel.accountId}`} checked={panel.selected.includes(entry.fileId)} onchange={event=>toggle(panel,entry.fileId,event.currentTarget.checked)} disabled={working||!panel.complete}/></td><td class="folder-name"><Folder size={15}/><span title={entry.path}>{entry.name}</span></td><td class="folder-date">{entry.modifiedAt?new Date(entry.modifiedAt).toLocaleDateString('en-GB',{timeZone:'Asia/Bangkok'}):'—'}</td><td><button class="icon-btn" aria-label={`Rename ${entry.name} in account ${panel.accountId}`} title="Rename on TeraBox" onclick={()=>beginRename(panel,entry)} disabled={working||!panel.complete}><Pencil size={15}/></button></td></tr>{/each}{/if}
     </tbody></table>
    </div>
    <div class="panel-foot"><span>{folders(panel).length} folders · {panel.selected.length} selected{panel.complete?'':' · partial list'}</span><button class="primary" onclick={()=>copy(index)} disabled={working||panel.loading||!panel.complete||!panel.selected.length||panel.selected.length>20||!selectedAccount(panels[1-index].accountId)}>{#if index===0}<ArrowRight size={16}/>{:else}<ArrowLeft size={16}/>{/if} Copy to account {panels[1-index].accountId||'—'}</button></div>
   </section>
  {/each}
 </div>
 <p class="drive-note"><Check size={15}/> Copying creates a 7-day share link and saves a copy in the other account. Source folders are kept. Select up to 20 folders per operation; the destination session needs jsToken.</p>
</div>

<style>
 .drive-page{min-width:0}.drive-heading{display:flex;justify-content:space-between;gap:20px;align-items:flex-start;margin-bottom:24px}.drive-heading h1{font-size:clamp(2rem,3vw,3rem);margin:5px 0}.drive-heading h1 span{color:#5bd4ef}.drive-heading p{color:#9db2c5;margin:0}.drive-actions{display:flex;gap:8px;flex-wrap:wrap}.drive-columns{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:18px}.drive-panel{min-width:0;background:var(--surface,#101b2b);border:1px solid var(--line,#314d6b);border-radius:14px;padding:18px;display:flex;flex-direction:column}.panel-head{display:flex;justify-content:space-between;align-items:center}.panel-head h2{display:flex;align-items:center;gap:9px;margin:5px 0 12px;font-size:20px}.connection-dot{display:inline-block;flex:none;width:10px;height:10px;border-radius:50%;background:#8291a0;box-shadow:0 0 0 2px #8291a033}.connection-dot.connected{background:#30c779;box-shadow:0 0 0 2px #30c77933}.connection-dot.readonly{background:#f3b84a;box-shadow:0 0 0 2px #f3b84a33}.connection-dot.failed{background:#f06464;box-shadow:0 0 0 2px #f0646433}.drive-readonly{color:#f3b84a;font-size:12px;margin:0 0 10px}.account-select{display:flex;flex-direction:column;gap:6px;font-size:12px}.account-select select,.rename-form input{background:#0a1423;color:#edf4fb;border:1px solid #314d6b;border-radius:7px;padding:9px;min-height:40px}.drive-root{color:#9db2c5;font-size:12px;overflow-wrap:anywhere}.folder-scroll{height:min(58vh,620px);min-height:300px;overflow:auto;border:1px solid #314d6b;border-radius:8px}.folder-scroll table{width:100%;border-collapse:collapse;font-size:12px}.folder-scroll th{position:sticky;top:0;background:#122238;text-align:left;color:#9db2c5;padding:10px 8px;z-index:1}.folder-scroll td{border-top:1px solid #25384c;padding:8px}.folder-name{display:flex;align-items:center;gap:7px;min-width:0}.folder-name span{overflow-wrap:anywhere}.folder-date{white-space:nowrap;color:#9db2c5}.panel-foot{display:flex;justify-content:space-between;align-items:center;gap:8px;margin-top:14px;font-size:12px;color:#9db2c5}.panel-foot button{white-space:nowrap}.drive-note{display:flex;align-items:center;gap:8px;color:#9db2c5;font-size:12px;margin-top:18px}.rename-form{display:flex;align-items:end;gap:9px;padding:14px;margin:0 0 18px;background:#122238;border:1px solid #314d6b;border-radius:9px}.rename-form label{display:flex;flex-direction:column;gap:5px;flex:1;font-size:12px}.rename-form button{height:40px}@media(max-width:1050px){.drive-columns{grid-template-columns:1fr}.folder-scroll{height:380px}}@media(max-width:650px){.drive-heading{flex-direction:column}.panel-foot{flex-wrap:wrap}.panel-foot button{width:100%}}
</style>
