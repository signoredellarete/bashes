<script>
  import iconX from '@tabler/icons/outline/x.svg?raw';
  import iconTrash from '@tabler/icons/outline/trash.svg?raw';
  let { load, catalog, install, uninstall, confirmUninstall, save, restoreFocus, notifyError } = $props();
  let visible = $state(false), busy = $state(''), loading = $state(false);
  let plugins = $state([]), offers = $state([]), problem = $state('');
  let generation = 0;
  let rows = $derived([...plugins.map(p => ({ local:p, offer:offers.find(o=>o.id===p.id) })),
    ...offers.filter(o=>!plugins.some(p=>p.id===o.id)).map(offer=>({local:null,offer}))]);
  function newer(a,b) {
    return a.localeCompare(b, 'en', {numeric:true}) > 0;
  }
  export function isOpen(){return visible}
  export async function open(){
    if(visible)return;
    visible=true;
    await refresh();
  }
  async function refresh(){
    const token=++generation;loading=true;problem='';offers=[];
    try {
      const inv=await load();if(token!==generation)return;plugins=inv.plugins??[];
      const online=await catalog();if(token===generation)offers=online??[];
    }catch(err){if(token===generation)problem=String(err)}
    finally{if(token===generation)loading=false}
  }
  export function close(){if(busy)return;generation++;visible=false;restoreFocus()}
  async function change(local,offer,action){
    if(busy)return;
    busy=(local??offer).id;
    try{
      if(action==='uninstall'){
        if(!await confirmUninstall(local))return;
        await uninstall(local.id);
      }else if(action==='install')await install(offer.id,offer.version);
      else if(!await save([local],[{...local,enabled:!local.enabled}]))return;
      plugins=(await load()).plugins??[];
    }catch(err){notifyError(String(err))}
    finally{busy=''}
  }
</script>
<section id="plugins-panel" class="slide-panel" class:open={visible} hidden={!visible}>
  <button class="panel-scrim" type="button" aria-label="Close plugins" onclick={close}></button>
  <div id="plugins-form" class="panel-card">
    <header class="panel-header"><div><p class="eyebrow">Bashes</p><h3>Plugins</h3></div>
      <button class="close-panel" type="button" title="Close" disabled={!!busy} onclick={close}>{@html iconX}</button></header>
    <fieldset class="settings-group" disabled={!!busy}><legend>Plugin catalog</legend>
      {#each rows as {local,offer}}
        <div class="settings-plugin-row"><span class="settings-plugin-copy">
          <strong>{(local??offer).name}</strong>
          <span class="settings-plugin-version">{local?.version ?? offer?.version ?? ''}</span>
          {#if local?.version && offer && newer(offer.version,local.version)}<small>Update available: {offer.version}</small>{/if}
          {#if local?.description}<small>{local.description}</small>{/if}
          {#if local?.error}<small>{local.error}</small>{/if}
        </span>
        <div class="plugin-actions">
        {#if offer && (!local?.version || newer(offer.version,local.version))}
          <button type="button" onclick={()=>change(local,offer,'install')}>{local?.version?'Update':'Install'}</button>
        {/if}
        {#if local?.available || local?.enabled}
          <button type="button" class="secondary" onclick={()=>change(local,offer,'toggle')}>{local.enabled?'Disable':'Enable'}</button>
        {/if}
        {#if local?.managed && !local.enabled}
          <button type="button" class="secondary" title="Uninstall" aria-label="Uninstall" onclick={()=>change(local,offer,'uninstall')}>{@html iconTrash}</button>
        {/if}
        {#if busy && busy===(local??offer).id}<small role="status">Working…</small>{/if}
        </div></div>
      {/each}
      {#if loading}<p role="status">Checking online catalog…</p>
      {:else if problem}<p role="status">{problem}</p>
      {:else if !rows.length}<p>No compatible plugins available.</p>{/if}
    </fieldset>
    <footer class="panel-actions"><button type="button" class="secondary" disabled={loading||!!busy} onclick={refresh}>Refresh</button>
      <button type="button" disabled={!!busy} onclick={close}>Close</button></footer>
  </div>
</section>
