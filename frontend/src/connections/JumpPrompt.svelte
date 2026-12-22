<script>
  import { onMount, tick } from 'svelte';
  let { onRuntimeEvent, answer } = $props();
  let queue = $state([]);
  let prompt = $derived(queue[0]);
  let dialog = $state();

  onMount(() => {
    const show = onRuntimeEvent('ssh:jump-prompt', async request => {
      queue.push(request);
      await tick();
      dialog?.showModal();
    });
    const hide = onRuntimeEvent('ssh:jump-dismiss', async id => {
      queue = queue.filter(item => item.id !== id);
      await tick();
      if (prompt) dialog?.showModal();
    });
    return () => { show(); hide(); };
  });
</script>

{#if prompt}
  {#key prompt.id}
    <dialog bind:this={dialog} aria-labelledby="jump-title"
      oncancel={event => { event.preventDefault(); answer(prompt.id, false, ''); }}>
      <form onsubmit={event => {
        event.preventDefault();
        answer(prompt.id, true, event.currentTarget.elements.secret?.value ?? '');
      }}>
        <p class="eyebrow">SSH jump host</p>
        <h3 id="jump-title">{prompt.target}</h3>
        {#if prompt.kind === 'trust'}
          <p>Verify this host key before trusting it:</p>
          <code>{prompt.detail}</code>
        {:else}
          <label>{prompt.kind === 'password' ? 'Password' : 'Key passphrase'}
            <input name="secret" type="password" required autocomplete="off" />
          </label>
        {/if}
        <footer class="panel-actions">
          <button type="button" class="secondary" onclick={() => answer(prompt.id, false, '')}>Cancel</button>
          <button type="submit">{prompt.kind === 'trust' ? 'Trust host' : 'Connect'}</button>
        </footer>
      </form>
    </dialog>
  {/key}
{/if}

<style>
  dialog { width: min(390px, 94vw); border: 0; border-radius: 8px; padding: 18px; color: #1f2933; overflow-wrap: anywhere; }
  dialog::backdrop { background: rgb(16 20 24 / 42%); }
  form, label { display: grid; gap: 8px; grid-template-columns: minmax(0, 1fr); }
  p, h3 { margin: 0; }
  input { min-width: 0; }
</style>
