<script>
 import { onMount } from 'svelte';
 import { Check, X, RefreshCw } from '@lucide/svelte';
 import { parseTeraBoxCurl } from './teraboxCurl.js';
 let { api, onclose } = $props();
 let accounts=$state([]), accountID=$state(1), working=$state(false);
	const nextAccountID=$derived(Math.max(0,...accounts.map(account=>account.id))+1);
 let label=$state(''), root=$state('/'), source=$state(''), host=$state('www.terabox.com');
 let cookie=$state(''), bdstoken=$state(''), jsToken=$state(''), tokenOnly=$state('');
 let error=$state(''), notice=$state('');
 let curlOpen=$state(false), curlInput=$state(''), curlError=$state('');
 let statuses=$state({}), checking=$state(false), statusController;
 function modal(node){node.showModal();return {destroy(){node.close();}};}
 function clearSecrets(){cookie='';bdstoken='';jsToken='';tokenOnly='';curlInput='';curlError='';}
 function changeAccount(){
  const account=accounts.find(a=>a.id===accountID);
  label=account?.label||`Account ${accountID}`;
  root=account?.root||'/';source=account?.source||'';
  host=account?.host||'www.terabox.com';
  clearSecrets();error='';notice='';
 }
 function closeAuth(){if(working)return;curlOpen=false;clearSecrets();onclose();}
 function closeCurlImport(){curlOpen=false;curlInput='';curlError='';}
 function applyCurl(event){
  event.preventDefault();
  try{
   const parsed=parseTeraBoxCurl(curlInput);
   cookie=parsed.cookie;jsToken=parsed.jsToken;bdstoken=parsed.bdstoken;host=parsed.host;
   closeCurlImport();error='';notice=parsed.bdstoken?'Cookie, jsToken, bdstoken and host filled from cURL. Save the account session to connect.':'Cookie, jsToken and host filled from cURL. No bdstoken was present; rename may require it. Save the account session to connect.';
  }catch(e){curlError=e.message;}
 }
 async function loadAccounts(){const result=await api('/admin/terabox/accounts');accounts=result.accounts;}
 async function checkStatuses(){
  statusController?.abort();statusController=new AbortController();const controller=statusController;
  statuses=Object.fromEntries(accounts.map(account=>[account.id,{ok:null,message:'Checking connection…'}]));checking=accounts.length>0;
  await Promise.all(accounts.map(async account=>{
   try{const result=await api(`/admin/terabox/accounts/${account.id}/status`,{signal:controller.signal});if(statusController===controller)statuses={...statuses,[account.id]:result};}
   catch(e){if(e.name!=='AbortError'&&statusController===controller)statuses={...statuses,[account.id]:{ok:null,message:'Connection check unavailable; retry'}};}
  }));
  if(statusController===controller)checking=false;
 }
 function addAccount(){accountID=nextAccountID;changeAccount();}
 onMount(()=>{working=true;loadAccounts().then(()=>{accountID=accounts[0]?.id||1;changeAccount();checkStatuses();}).catch(e=>error=e.message).finally(()=>working=false);return ()=>{statusController?.abort();clearSecrets();};});
 async function saveAccount(event){
  event.preventDefault();working=true;error='';notice='';
  try{
   await api(`/admin/terabox/accounts/${accountID}`,{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({label,root,source,host,cookie,bdstoken,jsToken})});
   clearSecrets();await loadAccounts();changeAccount();notice='Session saved securely. Checking connection…';checkStatuses();
  }catch(e){error=e.message;}finally{working=false;}
 }
 async function saveTokenOnly(event){
  event.preventDefault();working=true;error='';notice='';
  try{
   await api(`/admin/terabox/accounts/${accountID}/bdstoken`,{method:'PATCH',headers:{'Content-Type':'application/json'},body:JSON.stringify({bdstoken:tokenOnly})});
   tokenOnly='';notice='bdstoken saved. Existing Cookie and jsToken were kept. Checking connection…';checkStatuses();
  }catch(e){error=e.message;}finally{working=false;}
 }
</script>

<dialog class="tera-auth-dialog" use:modal oncancel={event=>{event.preventDefault();closeAuth();}} aria-labelledby="tera-auth-title">
 <div class="editor-heading"><div><span class="eyebrow">PRIVATE DRIVE CONNECTION</span><h2 id="tera-auth-title">TeraBox auth</h2></div><button class="icon-btn" aria-label="Close TeraBox auth" disabled={working} onclick={closeAuth}><X size={20}/></button></div>
 <p class="review-note">Connect each account with its logged-in browser session. Credentials are encrypted on the backend and never shown again.</p>
 <div class="account-picker"><label>TeraBox account<select aria-label="TeraBox account" bind:value={accountID} onchange={changeAccount} disabled={working}>{#each accounts as account}<option value={account.id}>{account.label}</option>{/each}{#if !accounts.some(account=>account.id===accountID)}<option value={accountID}>Account {accountID} — new</option>{/if}</select></label><button type="button" class="primary secondary" onclick={addAccount} disabled={working}>Add account</button></div>
 <div class="account-status-heading"><strong>Connection status</strong><button type="button" class="text-btn" onclick={checkStatuses} disabled={working||checking||!accounts.length}><RefreshCw size={14}/> Check connections</button></div>
 <div class="account-status-list" aria-label="TeraBox connection status">{#each accounts as account}<div class="account-status-row"><span class="connection-dot" class:connected={statuses[account.id]?.ok===true&&statuses[account.id]?.writeReady===true} class:readonly={statuses[account.id]?.ok===true&&statuses[account.id]?.writeReady===false} class:failed={statuses[account.id]?.ok===false} role="img" aria-label={`${account.label}: ${statuses[account.id]?.ok===true?(statuses[account.id]?.writeReady?'connected':'connected with limited actions'):statuses[account.id]?.ok===false?'connection failed':'checking'}`}></span><strong>{account.label}</strong><small>{statuses[account.id]?.message||'Checking connection…'}</small></div>{/each}{#if !accounts.length}<p class="review-note">Save an account to check its connection.</p>{/if}</div>
 <details><summary>How to connect an account</summary><p>Log in to TeraBox in your browser. Open Developer Tools → Network and select a successful <code>/api/list</code> or <code>/api/user/getinfo</code> request, then Copy as cURL (bash). This fills the hostname, Cookie and jsToken, plus bdstoken when the request includes it. Rename may require bdstoken from the same session. Do not paste these values into chat.</p></details>
 {#if error}<p class="alert error" role="alert">{error}</p>{/if}
 {#if notice}<p class="alert success" role="status">{notice}</p>{/if}
 {#if accounts.find(account=>account.id===accountID)?.configured}
  <form onsubmit={saveTokenOnly} class="tera-account-form token-only-form">
   <strong>Add optional bdstoken to saved session</strong>
   <p class="review-note">Cookie, jsToken, API host and account details stay as saved.</p>
   <label>bdstoken<input type="password" autocomplete="off" bind:value={tokenOnly} maxlength="2000" required disabled={working}/></label>
   <button class="primary secondary" disabled={working}><Check size={16}/> Save bdstoken only</button>
  </form>
 {/if}
 <form onsubmit={saveAccount} class="tera-account-form">
  <strong>{accounts.find(account=>account.id===accountID)?.configured?'Replace full session':'Connect new account'}</strong>
  <div class="form-row"><label>Account label<input bind:value={label} placeholder={`Account ${accountID}`} maxlength="80" required disabled={working}/></label><label>Source / seller<input bind:value={source} maxlength="300" placeholder="Source saved with imported sets" disabled={working}/></label></div>
  <label>Root folder path<input bind:value={root} placeholder="/" maxlength="1500" required disabled={working}/><small>Scan and Get names read only entries directly inside this folder.</small></label>
  <label>API host<select bind:value={host} disabled={working}><option value="www.terabox.com">www.terabox.com</option><option value="dm.terabox.com">dm.terabox.com</option><option value="dm.terabox.app">dm.terabox.app</option></select><small>Use the hostname of the successful TeraBox request.</small></label>
  <button type="button" class="text-btn tera-curl-trigger" disabled={working} onclick={()=>{curlInput='';curlError='';curlOpen=true;}}>Paste cURL to fill session</button>
  <label>Session Cookie<input type="password" autocomplete="off" bind:value={cookie} maxlength="16000" placeholder="Contains ndus=…" required disabled={working}/></label>
  <div class="form-row"><label>bdstoken<input type="password" autocomplete="off" bind:value={bdstoken} maxlength="2000" disabled={working}/><small>Can be left blank; rename and copy will be attempted with jsToken.</small></label><label>jsToken<input type="password" autocomplete="off" bind:value={jsToken} maxlength="4000" disabled={working}/></label></div>
  <button class="primary secondary" disabled={working}><Check size={16}/> Save account session</button>
 </form>
</dialog>

{#if curlOpen}
 <dialog class="tera-curl-dialog" use:modal oncancel={event=>{event.preventDefault();closeCurlImport();}} aria-labelledby="tera-curl-title">
  <div class="editor-heading"><h2 id="tera-curl-title">Import TeraBox cURL</h2><button type="button" class="icon-btn" aria-label="Close cURL import" onclick={closeCurlImport}><X size={20}/></button></div>
  <p class="review-note">Paste the Bash cURL command for a successful TeraBox <code>/api/list</code> or <code>/api/user/getinfo</code> request. Cookie, jsToken, API host and any bdstoken in the request will fill the account form. The command stays in this browser and is cleared when this window closes.</p>
  <form onsubmit={applyCurl}>
   <label>cURL command<textarea bind:value={curlInput} oninput={()=>curlError=''} rows="10" spellcheck="false" autocomplete="off" required placeholder="curl --url 'https://dm.terabox.com/api/list?jsToken=…' -b 'ndus=…'"></textarea></label>
   {#if curlError}<p class="alert error" role="alert">{curlError}</p>{/if}
   <div class="editor-footer"><button type="button" class="text-btn" onclick={closeCurlImport}>Cancel</button><button class="primary" type="submit">Fill session fields</button></div>
  </form>
 </dialog>
{/if}

<style>
 .tera-auth-dialog,.tera-curl-dialog{width:min(760px,94vw);max-height:90vh;padding:24px;border:1px solid var(--line,#ddd);border-radius:16px;background:var(--surface,#101b2b);color:#edf4fb;overflow:auto}
 .tera-auth-dialog::backdrop,.tera-curl-dialog::backdrop{background:#15151bcc;backdrop-filter:blur(4px)}
 .tera-curl-dialog form,.tera-account-form{display:grid;gap:14px}
 .tera-curl-dialog textarea{width:100%;min-height:220px;resize:vertical;padding:12px;border:1px solid #314d6b;border-radius:7px;background:#0a1423;color:#edf4fb;font:12px/1.5 ui-monospace,monospace}
 .tera-curl-trigger{justify-self:start}
 .account-picker{display:flex;align-items:end;gap:12px}.account-picker label{flex:1}.account-picker button{min-height:40px;margin-bottom:8px;white-space:nowrap}
 .account-status-heading{display:flex;justify-content:space-between;align-items:center;margin-top:10px;font-size:12px}.account-status-heading .text-btn{font-size:12px}.account-status-list{display:grid;gap:7px;margin:7px 0 14px}.account-status-row{display:flex;align-items:center;gap:9px;font-size:12px}.account-status-row strong{min-width:90px}.account-status-row small{color:#a7bed0}.connection-dot{display:inline-block;flex:none;width:10px;height:10px;border-radius:50%;background:#8291a0;box-shadow:0 0 0 2px #8291a033}.connection-dot.connected{background:#30c779;box-shadow:0 0 0 2px #30c77933}.connection-dot.readonly{background:#f3b84a;box-shadow:0 0 0 2px #f3b84a33}.connection-dot.failed{background:#f06464;box-shadow:0 0 0 2px #f0646433}
 .tera-account-form{margin:20px 0}.form-row{display:flex;gap:14px;flex-wrap:wrap}.form-row>label{flex:1;min-width:180px}
 .token-only-form{padding:14px;border:1px solid #314d6b;border-radius:9px;background:#122238}.token-only-form .review-note{margin:0}.token-only-form button{justify-self:start}
 label{display:flex;flex-direction:column;gap:6px;font-size:13px;font-weight:600;color:#edf4fb;margin:8px 0}input,select{min-width:0;width:100%;padding:10px;border:1px solid #314d6b;border-radius:7px;background:#0a1423;color:#edf4fb}
 .review-note{color:#cedbe9;font-size:12px}details>p{font-size:13px;line-height:1.7}summary{cursor:pointer}
 @media(max-width:600px){.tera-auth-dialog,.tera-curl-dialog{padding:16px}.form-row>label{min-width:100%}.account-picker{flex-wrap:wrap}.account-picker button{width:100%;margin:0}}
</style>
