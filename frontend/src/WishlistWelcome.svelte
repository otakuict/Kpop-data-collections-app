<script>
 import { onMount } from 'svelte';
 import { Image as ImageIcon } from '@lucide/svelte';
 import { displayDate } from './catalog.js';
 import { sourceHue } from './source-colors.js';
 let { sets, onclose, onopen } = $props();
 let dontShow=$state(false);
 const headline='Before you dive in, do you have any of these';
 let typed=$state(''), finished=$state(false), arriving=$state(true);
 onMount(()=>{
  if(window.matchMedia('(prefers-reduced-motion: reduce)').matches){typed=headline;finished=true;arriving=false;return;}
  let index=0;
  const arrivalTimer=setTimeout(()=>arriving=false,800+Math.min(Math.max(sets.length-1,0),30)*180);
  const timer=setInterval(()=>{
   typed=headline.slice(0,++index);
   if(index>=headline.length){finished=true;clearInterval(timer);}
  },25);
  return()=>{clearInterval(timer);clearTimeout(arrivalTimer);};
 });
 function modal(node){node.showModal();return {destroy(){node.close();}};}
</script>

<dialog class="wishlist-welcome" class:arriving={arriving} use:modal aria-labelledby="wishlist-welcome-title" oncancel={event=>{event.preventDefault();onclose(null,dontShow);}} onclick={event=>{if(!event.target.closest('.wishlist-welcome-card,.wishlist-welcome-preference'))onclose(event,dontShow);}}>
 <div class="wishlist-welcome-content">
  <header class="wishlist-welcome-header"><h2 id="wishlist-welcome-title" aria-label="Before you dive in, do you have any of these?">{typed}{#if finished}<span>?</span>{:else}<i class="wishlist-typing-caret" aria-hidden="true"></i>{/if}</h2></header>
  <div class="wishlist-welcome-grid">{#each sets as set,index (set.id)}
   <button class="wishlist-welcome-card" data-wishlist-set-id={set.id} style={`--drop-delay: ${Math.min(index, 30)*180}ms`} onclick={()=>onopen(set)} aria-label={`View ${set.title}`}>
    <span class="wishlist-welcome-image">{#if set.images?.length}<img src={set.images[0].url} alt="" loading={index<4?'eager':'lazy'}/>{:else}<ImageIcon size={32}/>{/if}<span class="wishlist-welcome-ribbon">Wish list</span></span>
    <span class="wishlist-welcome-meta"><small>{displayDate(set.date)}</small><strong>{set.title}</strong><span class="wishlist-welcome-tags"><span class="group-tag" style={`--artist-hue: ${sourceHue(set.group)??190}`}>{set.group}</span><span class="source-badge" class:unlisted={!set.source?.trim()} class:yoichi={set.source?.trim().toLowerCase()==='yoichi69'} style={`--shop-hue: ${sourceHue(set.source||'')??0}`}>{set.source || 'Source unlisted'}</span></span></span>
   </button>
  {/each}</div>
  <label class="wishlist-welcome-preference"><input type="checkbox" bind:checked={dontShow}/> Don’t show it again</label>
 </div>
</dialog>
