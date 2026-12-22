<script>
  import iconX from '@tabler/icons/outline/x.svg?raw';
  import iconPlus from '@tabler/icons/outline/plus.svg?raw';
  let { choices, jumps = $bindable() } = $props();
  let via = $state(jumps.length > 0);
  let previous = [];
  function display(hop) {
    return choices.find(choice => choice.id === hop.resourceId)?.label ?? hop.address ?? '';
  }

  function changeType(event) {
    via = event.currentTarget.value === 'jump';
    if (!via) previous = jumps;
    jumps = via ? (previous.length ? previous : [{ address: '' }]) : [];
  }
</script>

<label>
  <span>Connection type</span>
  <select value={via ? 'jump' : 'direct'} onchange={changeType}>
    <option value="direct">Direct</option>
    <option value="jump">Via jump host</option>
  </select>
</label>
{#if via}
  <div class="jumps">
    {#each jumps as hop, index}
      <div class="hop">
        <label>
          <span>Jump host {index + 1}</span>
          <input required list="jump-options-{index}" placeholder="Select or enter username@host[:port]"
            value={display(hop)} autocomplete="off" autocapitalize="none" autocorrect="off" spellcheck="false"
            onfocus={event => { if (hop.resourceId) event.currentTarget.select(); }}
            oninput={event => {
              const address = event.currentTarget.value;
              const saved = choices.find(choice => choice.label === address);
              jumps[index] = saved ? { resourceId: saved.id } : { address };
            }} />
          <datalist id="jump-options-{index}">
            {#each choices as choice}
              {#if !jumps.some(other => other !== hop && other.resourceId === choice.id)}
                <option value={choice.label}></option>
              {/if}
            {/each}
          </datalist>
        </label>
        <button type="button" class="close-panel" title="Remove jump host" aria-label="Remove jump host {index + 1}"
          onclick={() => { jumps.splice(index, 1); if (!jumps.length) via = false; }}>{@html iconX}</button>
      </div>
    {/each}
    {#if jumps.length < 8}
      <button type="button" class="secondary add" onclick={() => jumps.push({ address: '' })}>
        {@html iconPlus} Add jump host
      </button>
    {/if}
  </div>
{/if}

<style>
  .jumps { display: grid; gap: 10px; min-width: 0; border-left: 2px solid #dfe3e9; padding-left: 10px; }
  .hop { display: grid; grid-template-columns: minmax(0, 1fr) 28px; gap: 6px; align-items: end; }
  .hop :is(label, input) { min-width: 0; width: 100%; }
  .hop button { margin-bottom: 3px; }
  .jumps :global(svg) { width: 16px; height: 16px; }
  .add { justify-self: start; display: flex; align-items: center; gap: 4px; }
</style>
