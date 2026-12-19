<script>
 import { onMount } from 'svelte';
 import CardCarousel from './CardCarousel.svelte';
 import GalleryTable from './GalleryTable.svelte';
 import WishlistWelcome from './WishlistWelcome.svelte';
 import AnalyticsConsent from './AnalyticsConsent.svelte';
 import { consentKey, readAnalyticsConsent, saveAnalyticsConsent } from './analytics-consent.js';
 import { sourceHue } from './source-colors.js';
 import { floatingCard } from './floating-card.js';
 import { Asterisk, ArrowUpRight, ArrowRight, Search, X, ChevronLeft, ChevronRight, Image as ImageIcon, LayoutGrid, TableProperties, CircleHelp, Send, Copy, Check } from '@lucide/svelte';
 import { displayDate, groupSets, queryString } from './catalog.js';
 const initial = new URLSearchParams(window.location.search);
 let ribbon=$state(initial.get('ribbon')||''), q=$state((initial.get('q')||'').trim()), group=$state(initial.get('group')||''), from=$state(initial.get('from')||''), to=$state(initial.get('to')||''), sort=$state(initial.get('sort')||'newest');
 let by=$state('none'), page=$state(0), items=$state([]), total=$state(0), facets=$state({groups:[],total:0,ready:0});
 let loading=$state(true), error=$state(''), mounted=$state(false), selected=$state(null), imageIndex=$state(0), landscape=$state(false), about=$state(false), copiedId=$state(null);
 let loadingMore=$state(false), moreError=$state('');
 let online=$state(null);
 let consentChoice=$state(null), consentPanel=$state();
 let preferencePersisted=false, presenceRequest, cookieRemoval=Promise.resolve();
 let view=$state(initial.get('view')==='table'?'table':'cards');
 let wishlistWelcome=$state(false), wishlistSets=$state([]), wishlistClosing=false;
 let wishlistChecking=false, wishlistSignature='', wishlistSeenThisVisit='';
 const wishlistDismissedKey='bias.wishlist-welcome.dismissed-version.v1';
 let activeRequest, timer, queryVersion=0;
 let cardOrigin,dialogNode,openingAnimation,closing=false;
 const sections=$derived(groupSets(items,by));
 const filtered=$derived(Boolean(q||group||ribbon||from||to));
 const backoffice=import.meta.env.VITE_BACKOFFICE_URL || 'http://localhost:5174';
 const contacts=[{name:'Ganknow',url:'https://ganknow.com/OtakuICETEA',description:'@OtakuICETEA'},{name:'Telegram',url:'https://t.me/madaomg',description:'@madaomg'}];
 async function json(url,signal) { const response=await fetch(url,{signal});const result=await response.json();if(!response.ok)throw new Error(result.error||'Unable to load the archive');return result; }
 async function load(filters,nextPage=1,version=queryVersion) {
  activeRequest?.abort();const controller=new AbortController();activeRequest=controller;
  const append=nextPage>1;
  if(append){loadingMore=true;moreError='';}else{loading=true;error='';}
  try {
   const result=await json(`/api/sets?${queryString({...filters,page:nextPage,limit:24})}`,controller.signal);
   if(version!==queryVersion||activeRequest!==controller)return;
   items=append?[...items,...result.items]:result.items;total=result.total;page=nextPage;
  }
  catch(e) {if(e.name!=='AbortError'&&version===queryVersion){if(append)moreError=e.message;else error=e.message;}}
  finally {if(activeRequest===controller){loading=false;loadingMore=false;}}
 }
 $effect(()=>{
  const filters={q,group,ribbon,from,to,sort};
  if(mounted){
   const version=++queryVersion;activeRequest?.abort();activeRequest=null;
   const collection=document.getElementById('collection');
   if(collection&&window.scrollY>collection.offsetTop)window.scrollTo({top:collection.offsetTop,behavior:'instant'});
   items=[];total=0;page=0;loading=true;loadingMore=false;error='';moreError='';
   timer=setTimeout(()=>load(filters,1,version),200);
  }
  return()=>clearTimeout(timer);
 });
 $effect(()=>{
  const query=queryString({q,group,ribbon,from,to,sort,view:view==='table'?'table':''});
  if(mounted)window.history.replaceState(null,'',`${window.location.pathname}${query?`?${query}`:''}${window.location.hash}`);
 });
 function clearVisitorCookie(){cookieRemoval=cookieRemoval.then(()=>fetch('/api/presence',{method:'DELETE',cache:'no-store',keepalive:true})).catch(()=>{});}
 function syncConsent(){
  consentChoice=readAnalyticsConsent();preferencePersisted=consentChoice!==null;
  if(consentChoice!=='accepted'){presenceRequest?.abort();online=null;clearVisitorCookie();}
 }
 function chooseConsent(choice){
  saveAnalyticsConsent(choice);consentChoice=choice;preferencePersisted=readAnalyticsConsent()===choice;
  if(choice!=='accepted'){presenceRequest?.abort();online=null;clearVisitorCookie();}
 }
 function showCookieSettings(){close();consentPanel.openSettings();}
 $effect(()=>{
  if(!mounted||consentChoice!=='accepted')return;
  const controller=new AbortController();presenceRequest=controller;
  let pending=false;
  async function heartbeat(){
   if(document.hidden||pending)return;
   if(preferencePersisted&&readAnalyticsConsent()!=='accepted'){syncConsent();return;}
   pending=true;
   try{
    await cookieRemoval;
    if(controller.signal.aborted||document.hidden)return;
    const response=await fetch('/api/presence',{method:'POST',cache:'no-store',headers:{'X-Gallery-Analytics-Consent':'accepted'},signal:controller.signal});
    if(!response.ok)throw new Error('Presence unavailable');
    const result=await response.json();
    if(!controller.signal.aborted)online=result.online;
   }catch(e){if(e.name!=='AbortError')online=null;}
   finally{pending=false;}
  }
  function visible(){if(!document.hidden)heartbeat();}
  heartbeat();
  const interval=setInterval(heartbeat,20000);
  document.addEventListener('visibilitychange',visible);
  return()=>{controller.abort();clearInterval(interval);document.removeEventListener('visibilitychange',visible);};
 });
 onMount(()=>{
  syncConsent();mounted=true;
  offerWishlist();
  json('/api/facets').then(result=>facets=result).catch(()=>{});
  function changed(event){if(event.key===null||event.key===consentKey)syncConsent();}
  function reconnected(){if(consentChoice!=='accepted')clearVisitorCookie();}
  function checkWishlist(){if(!document.hidden)offerWishlist();}
  const wishlistPoll=setInterval(checkWishlist,30000);
  window.addEventListener('storage',changed);window.addEventListener('online',reconnected);
  window.addEventListener('focus',checkWishlist);document.addEventListener('visibilitychange',checkWishlist);
  return()=>{activeRequest?.abort();clearTimeout(copyTimer);clearInterval(wishlistPoll);window.removeEventListener('storage',changed);window.removeEventListener('online',reconnected);window.removeEventListener('focus',checkWishlist);document.removeEventListener('visibilitychange',checkWishlist);};
 });
 function loadMore(){if(!loading&&!loadingMore&&!error&&!moreError&&items.length<total)load({q,group,ribbon,from,to,sort},page+1);}
 function infiniteScroll(node){
  const observer=new IntersectionObserver(entries=>{if(entries.some(entry=>entry.isIntersecting))loadMore();},{rootMargin:'400px 0px'});
  observer.observe(node);
  return {update(){observer.unobserve(node);observer.observe(node);},destroy(){observer.disconnect();}};
 }
 function reset(){q='';group='';ribbon='';from='';to='';sort='newest';}
 function chooseGroup(name){group=name;}
 function pasteSearch(event){
  event.preventDefault();
  const input=event.currentTarget;
  input.setRangeText((event.clipboardData?.getData('text')||'').trim(),input.selectionStart,input.selectionEnd,'end');
  q=input.value.trim();
 }
 let copyTimer;
 async function copyName(set){
  try { await navigator.clipboard.writeText(set.title); copiedId=set.id; clearTimeout(copyTimer); copyTimer=setTimeout(()=>copiedId=null,2000); }
  catch { copiedId=null; }
 }
 function open(set,index=0,origin){cardOrigin=(origin||document.querySelector(`[data-set-id="${set.id}"]`))?.getBoundingClientRect();selected=set;imageIndex=index;landscape=false;}
 function close(event){
  event?.preventDefault?.();
  if(closing)return;
  if(!selected||!cardOrigin||!dialogNode||window.matchMedia('(prefers-reduced-motion: reduce)').matches){selected=null;about=false;return;}
  closing=true;
  const done=()=>{selected=null;about=false;closing=false;};
  const animation=openingAnimation?.playState==='running'
   ? openingAnimation
   : dialogNode.animate(genieFrames(cardOrigin,dialogNode.getBoundingClientRect()),{duration:560,easing:'ease-in-out',direction:'reverse'});
  if(animation===openingAnimation)animation.reverse();
  animation.finished.then(done,done);
 }
 function moveImage(direction){imageIndex=(imageIndex+direction+selected.images.length)%selected.images.length;landscape=false;}
 function imageLoaded(event){landscape=event.currentTarget.naturalWidth>event.currentTarget.naturalHeight;}
 async function offerWishlist(){
  if(!window.matchMedia('(min-width: 901px)').matches||wishlistWelcome||wishlistClosing||wishlistChecking)return;
  wishlistChecking=true;
  try {
   const first=await json('/api/sets?ribbon=wishlist&limit=200');
   const sets=[...(first.items||[])];
   for(let page=2;sets.length<first.total;page++){
    const next=await json(`/api/sets?ribbon=wishlist&limit=200&page=${page}`);
    if(!next.items?.length)break;
    sets.push(...next.items);
   }
   const signature=JSON.stringify(sets);
   let dismissed='';
   try {
    dismissed=localStorage.getItem(wishlistDismissedKey)||'';
    if(!dismissed&&localStorage.getItem('bias.wishlist-welcome.hidden.v1')==='1'){
     localStorage.setItem(wishlistDismissedKey,signature);
     localStorage.removeItem('bias.wishlist-welcome.hidden.v1');
     dismissed=signature;
    }
   } catch {}
   if(sets.length&&signature!==dismissed&&signature!==wishlistSeenThisVisit&&window.matchMedia('(min-width: 901px)').matches){wishlistSets=sets;wishlistSignature=signature;wishlistWelcome=true;}
  } catch { /* Retry when the tab becomes active or the next poll runs. */ }
  finally {wishlistChecking=false;}
 }
 function closeWishlist(event,dontShow=false,showHint=true){
  if(wishlistClosing)return;
  wishlistSeenThisVisit=wishlistSignature;
  try {if(dontShow)localStorage.setItem(wishlistDismissedKey,wishlistSignature);else localStorage.removeItem(wishlistDismissedKey);}catch{}
  if(!showHint){wishlistWelcome=false;return;}
  wishlistClosing=true;
  const dialog=document.querySelector('.wishlist-welcome');
  const boxes=[...dialog.querySelectorAll('.wishlist-welcome-card')].map(card=>card.getBoundingClientRect());
  const left=Math.min(...boxes.map(box=>box.left)),right=Math.max(...boxes.map(box=>box.right));
  const top=Math.min(...boxes.map(box=>box.top)),bottom=Math.max(...boxes.map(box=>box.bottom));
  const corners=[{x:left,y:top},{x:right,y:top},{x:left,y:bottom},{x:right,y:bottom}];
  dialog.classList.add('closing');
  setTimeout(()=>highlightRibbonFilter(corners,dialog),window.matchMedia('(prefers-reduced-motion: reduce)').matches?0:160);
 }
 function highlightRibbonFilter(corners,dialog){
  const target=document.querySelector('.ribbon-filter');
  if(!target){wishlistWelcome=false;wishlistClosing=false;return;}
  const visible=target.getBoundingClientRect();
  if(visible.top<0||visible.bottom>window.innerHeight)target.scrollIntoView({block:'center',behavior:'instant'});
  requestAnimationFrame(()=>{
   const bounds=target.getBoundingClientRect();
   const destinations=[
    {x:bounds.left,y:bounds.top},{x:bounds.right,y:bounds.top},
    {x:bounds.left,y:bounds.bottom},{x:bounds.right,y:bounds.bottom}
   ];
   function flash(){
    target.classList.remove('wishlist-filter-glow');void target.offsetWidth;target.classList.add('wishlist-filter-glow');
    setTimeout(()=>target.classList.remove('wishlist-filter-glow'),1200);
   }
   if(window.matchMedia('(prefers-reduced-motion: reduce)').matches){wishlistWelcome=false;wishlistClosing=false;flash();return;}
   const ns='http://www.w3.org/2000/svg';
   const trail=document.createElementNS(ns,'svg');trail.classList.add('wishlist-guide-trail');
   trail.setAttribute('viewBox',`0 0 ${window.innerWidth} ${window.innerHeight}`);
   const rays=corners.map((source,index)=>{
    const destination=destinations[index],shape=`M ${source.x} ${source.y} L ${destination.x} ${destination.y}`;
    const halo=document.createElementNS(ns,'path'),line=document.createElementNS(ns,'path'),head=document.createElementNS(ns,'circle'),sourceGlow=document.createElementNS(ns,'circle');
    for(const path of [halo,line]){path.setAttribute('d',shape);path.style.opacity='0';}
    halo.classList.add('wishlist-guide-ray-halo');line.classList.add('wishlist-guide-ray-line');head.classList.add('wishlist-guide-ray-head');head.setAttribute('r','4');
    head.style.opacity='0';
    sourceGlow.classList.add('wishlist-guide-ray-source');sourceGlow.setAttribute('cx',source.x);sourceGlow.setAttribute('cy',source.y);sourceGlow.setAttribute('r','6');
    trail.append(sourceGlow,halo,line,head);
    const length=line.getTotalLength();
    for(const path of [halo,line])path.style.strokeDasharray=`0 ${length}`;
    return{halo,line,head,length,delay:index*35,opacity:[1,.8,.7,.9][index]};
   });
   dialog.append(trail);
   const start=performance.now(),duration=620;
   function frame(now){
    const elapsed=now-start;
    for(const ray of rays){
     const progress=Math.min(1,Math.max(0,(elapsed-ray.delay)/duration));
     const drawn=Math.max(.1,ray.length*progress),point=ray.line.getPointAtLength(drawn);
     for(const path of [ray.halo,ray.line]){path.style.strokeDasharray=`${drawn} ${ray.length}`;path.style.opacity=String(progress?ray.opacity:0);}
     ray.head.setAttribute('cx',point.x);ray.head.setAttribute('cy',point.y);ray.head.style.opacity=progress&&progress<1?'1':'0';
    }
    if(elapsed<duration+110)requestAnimationFrame(frame);else{trail.remove();wishlistWelcome=false;wishlistClosing=false;flash();}
   }
   requestAnimationFrame(frame);
  });
 }
 function openWishlistSet(set){open(set,0,document.querySelector(`[data-wishlist-set-id="${set.id}"]`));}
 function keydown(e){if(e.key==='Escape')close();if(selected?.images.length>1&&e.key==='ArrowRight')moveImage(1);if(selected?.images.length>1&&e.key==='ArrowLeft')moveImage(-1);}
 function genieFrames(source,target){
   const dx=source.left+source.width/2-target.left-target.width/2,dy=source.top+source.height/2-target.top-target.height/2;
   return [
    {offset:0,transform:`translate(${dx}px,${dy}px) scale(${source.width/target.width},${source.height/target.height})`,clipPath:'polygon(0 0,100% 0,100% 100%,0 100%)',opacity:.55},
    {offset:.55,transform:`translate(${dx*.38}px,${dy*.48}px) scale(.8,.64) skewX(${dx<0?-8:8}deg)`,clipPath:'polygon(0 0,100% 8%,96% 100%,4% 91%)',opacity:1},
    {offset:.82,transform:'scale(1.02,.97)',clipPath:'polygon(0 0,100% 0,100% 100%,0 100%)'},
    {offset:1,transform:'none',clipPath:'polygon(0 0,100% 0,100% 100%,0 100%)'}
   ];
 }
 function modal(node){
  node.showModal();dialogNode=node;
  if(cardOrigin&&!window.matchMedia('(prefers-reduced-motion: reduce)').matches)openingAnimation=node.animate(genieFrames(cardOrigin,node.getBoundingClientRect()),{duration:560,easing:'ease-in-out'});
  return {destroy(){openingAnimation?.cancel();openingAnimation=null;dialogNode=null;cardOrigin=null;node.close();}};
 }
</script>

<svelte:window onkeydown={keydown}/>
<svelte:head><title>BIAS — Your bias. In focus.</title></svelte:head>

<header class="topbar">
 <a class="brand" href="/" aria-label="BIAS home"><span class="brand-mark"><Asterisk size={27} strokeWidth={2.6}/></span>Kpop Data<span class="brand-dot">®</span></a>
 <nav aria-label="Main navigation"><button class:active={by==='none'} onclick={()=>{by='none';reset();}}>Discover</button><button class:active={by==='group'} onclick={()=>by='group'}>Collections</button><button onclick={()=>about=true}>About the archive</button></nav>
 <a class="office-link" href={backoffice} target="_blank" rel="noreferrer">Back office <ArrowUpRight size={15}/></a>
</header>

<main class:consent-pending={consentChoice===null}>
 <section class="hero" aria-label="Archive introduction">
  <div class="hero-copy"><div class="eyebrow"><span class="tiny-dot"></span> THE K-POP IMAGE ARCHIVE <span class="edition">VOL. 001</span></div>
   <h1>OTAKU ICETEA.<br/><em>Collection.</em><span class="headline-star">✳</span></h1>
   <p>Every stage. Every era. A little closer.<br/>Explore a growing collection of K-pop image sets.</p>
   <a href="#collection" class="explore-link">Explore the archive <ArrowRight size={18}/></a>
   <div class="hero-stats"><div><strong>{facets.total || '—'}</strong><span>IMAGE SETS</span></div><div><strong>{facets.groups.length || '—'}</strong><span>GROUPS & ARTISTS</span></div><div class="online-stat" role="status" aria-label={consentChoice!=='accepted'?'Online count requires analytics consent':online===null?'Online count unavailable':`${online} consenting visitors online now`}><strong><span class="online-dot" class:offline={online===null}></span>{online ?? '—'}</strong><span>ONLINE NOW</span></div></div>
  </div>
  <section class="hero-contact" aria-label="Contact">
   <div class="eyebrow small">LET'S CONNECT</div><h2>Contact<span>.</span></h2>
   <p>For trades, requests, or a little hello.</p>
   <div class="contact-links">{#each contacts as contact}
    <a href={contact.url} target="_blank" rel="noreferrer" class="contact-link">
     <span class="contact-icon">{#if contact.name==='Telegram'}<Send size={20}/>{:else}<Asterisk size={23}/>{/if}</span>
     <span class="contact-copy"><strong>{contact.name}</strong><small>{contact.description}</small></span>
     <ArrowUpRight size={19}/>
    </a>
   {/each}</div>
  </section>
 </section>

 <section class="archive" id="collection">
  <div class="collection-content">
   <div class="collection-heading"><div class="quick-groups" aria-label="Filter by artist"><button class:selected={!group} aria-pressed={!group} onclick={()=>chooseGroup('')}><span>All sets</span><small>{facets.total}</small></button>{#each facets.groups as f}<button class:selected={group===f.name} aria-pressed={group===f.name} style={`--artist-hue: ${sourceHue(f.name)??190}`} onclick={()=>chooseGroup(f.name)}><span>{f.name}</span><small>{f.count}</small></button>{/each}</div></div>
   <div class="archive-filters"><label class="search-box"><Search size={17}/><input aria-label="Search image sets" placeholder="Search the archive..." bind:value={q} onpaste={pasteSearch} onblur={()=>q=q.trim()}/>{#if q}<button aria-label="Clear search" onclick={()=>q=''}><X size={13}/></button>{/if}</label><label>From <input aria-label="From date" type="date" bind:value={from}/></label><label>To <input aria-label="To date" type="date" bind:value={to}/></label>{#if filtered}<button class="reset" onclick={reset}><X size={13}/> Clear filters</button>{/if}<button class="collection-icon" aria-label={view==='cards'?'Switch to table view':'Switch to card view'} title={view==='cards'?'Table view':'Card view'} aria-pressed={view==='table'} aria-controls="collection-results" onclick={()=>view=view==='cards'?'table':'cards'}>{#if view==='cards'}<TableProperties size={23}/>{:else}<LayoutGrid size={23}/>{/if}</button></div>
   <div class="collection-toolbar"><div class="view-controls"><label class="ribbon-filter">Ribbon<select aria-label="Filter by ribbon type" bind:value={ribbon}><option value="">All types</option><option value="new">NEW</option><option value="selective">SELECTIVE</option><option value="wishlist">WISH LIST</option><option value="noTrade">NO TRADE</option></select></label><label>Group by<select aria-label="Group by" bind:value={by}><option value="none">None</option><option value="group">Artist</option><option value="date">Date</option></select></label><label>Sort<select aria-label="Sort sets" bind:value={sort}><option value="newest">Newest first</option><option value="oldest">Oldest first</option><option value="name">Name A–Z</option></select></label></div></div>
   {#if error}<div class="status error" role="alert"><CircleHelp size={25}/><h3>Couldn't load the archive</h3><p>{error}</p><button onclick={()=>load({q,group,ribbon,from,to,sort})}>Try again</button></div>
   {:else if loading}<div class="gallery-grid" aria-label="Loading image sets">{#each Array(6) as _}<div class="skeleton-card"><div></div><span></span><span></span></div>{/each}</div>
   {:else if !items.length}<div class="status"><Search size={30}/><h3>No moments found</h3><p>Try another artist, name, or date range.</p><button onclick={reset}>Reset filters <ArrowRight size={16}/></button></div>
   {:else}<div id="collection-results">{#each sections as section (section.label)}{#if section.label}<h3 class="section-label">{section.label}<span>{section.items.length} SETS LOADED</span></h3>{/if}{#if view==='table'}<GalleryTable items={section.items} onopen={open}/>{:else}<div class="gallery-grid">{#each section.items as set (set.id)}<div class="card-stage" use:floatingCard><article class="gallery-card" data-set-id={set.id} class:custom-color={!!set.style?.color} style={set.style?.color?`--card-color: ${set.style.color}`:undefined}><CardCarousel {set} number={String(items.indexOf(set)+1).padStart(3,'0')} onopen={open}/>{#if set.style?.wishlist}<span class="corner-ribbon ribbon-wishlist">Wish list</span>{/if}{#if set.style?.new}<span class="corner-ribbon ribbon-new">New</span>{/if}{#if set.style?.noTrade}<span class="corner-ribbon ribbon-no-trade">No trade</span>{/if}{#if set.style?.selective}<span class="corner-ribbon ribbon-selective">Selective</span>{/if}<div class="card-meta"><div class="card-date">{displayDate(set.date)}<button class="group-tag" style={`--artist-hue: ${sourceHue(set.group)??190}`} aria-label={`Filter by ${set.group}`} onclick={()=>chooseGroup(set.group)}>{set.group}</button></div><div class="card-title-row"><button class="card-title" onclick={()=>open(set)}>{set.title}</button><button class:copied={copiedId===set.id} class="copy-name" aria-label={copiedId===set.id?`Copied ${set.title}`:`Copy name ${set.title}`} title={copiedId===set.id?"Copied":"Copy name"} onclick={()=>copyName(set)}>{#if copiedId===set.id}<Check size={14}/> Copied{:else}<Copy size={15}/>{/if}</button></div><div class="card-source"><span class="source-badge" class:unlisted={!set.source.trim()} class:yoichi={set.source.trim().toLowerCase()==='yoichi69'} style={`--shop-hue: ${sourceHue(set.source)??0}`}>{set.source || 'Source unlisted'}</span>{#if set.example.startsWith('https://')}<a class="card-link" href={set.example} target="_blank" rel="noreferrer" aria-label={`Open example post for ${set.title}`}>Link <ArrowUpRight size={12}/></a>{/if}</div></div></article></div>{/each}</div>{/if}{/each}</div>
   <div class="load-status" use:infiniteScroll={items.length}>
    <span>Showing 1–{items.length} of {total} sets</span>
    {#if moreError}<div class="load-error" role="alert"><span>{moreError}</span><button onclick={()=>{moreError='';loadMore();}}>Retry loading more</button></div>
    {:else if loadingMore}<span role="status">Loading more sets…</span>
    {:else if items.length>=total}<span role="status">All sets loaded</span>
    {:else}<span>Scroll to discover more</span>{/if}
   </div>
   {/if}
  </div>
 </section>
 <footer><a class="brand" href="/">BIAS<span class="brand-dot">®</span></a><p>A little archive. A lot of love.</p><button class="cookie-settings-link" onclick={showCookieSettings}>Cookie settings</button><span>K-POP IMAGE ARCHIVE <Asterisk size={15}/></span></footer>
</main>

{#if selected||about}<div class="modal-backdrop" role="presentation" onclick={close}></div><dialog use:modal oncancel={close} class:about={about} class:landscape={landscape&&!about} aria-label={about?'About the archive':selected.title}><button class="modal-close" aria-label="Close dialog" onclick={close}><X size={20}/></button>
 {#if about}<div class="about-content"><span class="brand-mark"><Asterisk size={25}/></span><h2>Moments worth<br/><em>keeping.</em></h2><p>BIAS brings your K-pop collection together. Browse image sets by artist and date, and open each set for its source and preview.</p><p>The starting collection comes from the supplied Google Sheet. Previews are extracted from public example posts and stored in the archive. Some posts are missing or deleted; their records remain available.</p><a href="https://docs.google.com/spreadsheets/d/1z45mKRtLvTZth8b-uhqkMyjzxVtHI8b7YVcySQVeEkg/edit?gid=0" target="_blank" rel="noreferrer">View the source sheet <ArrowUpRight size={16}/></a></div>
 {:else}<div class="detail-image">{#if selected.images.length}<img src={selected.images[imageIndex].url} alt={selected.title} onload={imageLoaded}/>{#if selected.images.length>1}<div class="detail-pagination"><button aria-label="Previous image" onclick={()=>moveImage(-1)}><ChevronLeft size={18}/></button><span>{imageIndex+1} / {selected.images.length}</span><button aria-label="Next image" onclick={()=>moveImage(1)}><ChevronRight size={18}/></button></div>{/if}{:else}<div class="no-image"><ImageIcon size={40} strokeWidth={1}/><span>PREVIEW UNAVAILABLE</span><small>{selected.imageState==='missing'?'No example link in the source sheet.':'The original preview could not be retrieved.'}</small></div>{/if}</div><div class="detail-copy"><div class="eyebrow"><span class="group-tag" style={`--artist-hue: ${sourceHue(selected.group)??190}`}>{selected.group}</span></div><h2>{selected.title}</h2><dl><div><dt>Date added</dt><dd>{displayDate(selected.date)}</dd></div><div><dt>Source</dt><dd><span class="source-badge" class:unlisted={!selected.source.trim()} class:yoichi={selected.source.trim().toLowerCase()==='yoichi69'} style={`--shop-hue: ${sourceHue(selected.source)??0}`}>{selected.source||'Unlisted'}</span></dd></div><div><dt>Preview images</dt><dd>{selected.images.length}</dd></div></dl>{#if selected.notes}<p class="notes">{selected.notes}</p>{/if}{#if selected.importWarning}<p class="detail-warning">{selected.importWarning}</p>{/if}{#if selected.example.startsWith('https://')}<a class="source-link" href={selected.example} target="_blank" rel="noreferrer">Open example post <ArrowUpRight size={16}/></a>{:else if selected.example}<p class="notes">Source note: {selected.example}</p>{/if}<span class="detail-id">ARCHIVE / {String(selected.id).padStart(4,'0')}</span></div>{/if}
</dialog>{/if}

{#if wishlistWelcome}<WishlistWelcome sets={wishlistSets} onclose={closeWishlist} onopen={openWishlistSet}/>{/if}
<AnalyticsConsent bind:this={consentPanel} choice={consentChoice} onchange={chooseConsent}/>
