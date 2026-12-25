<script lang="ts">
  let { file, url, name }: { file?: File; url?: string; name: string } = $props();
  let src = $state(""),
    dialog = $state<HTMLDialogElement>();
  $effect(() => {
    if (!file) {
      src = url ?? "";
      return;
    }
    const objectURL = URL.createObjectURL(file);
    src = objectURL;
    return () => URL.revokeObjectURL(objectURL);
  });
</script>

{#if src}
  <button
    class="thumb"
    type="button"
    aria-label={name + " を拡大"}
    onclick={() => dialog?.showModal()}
  >
    <img {src} alt={name} />
  </button>
  <dialog bind:this={dialog} aria-label={name}>
    <button type="button" onclick={() => dialog?.close()}>閉じる</button>
    <img {src} alt={name} />
  </dialog>
{/if}

<style>
  .thumb {
    background: none;
    display: block;
    padding: 3px;
    max-width: 100%;
  }
  .thumb img {
    max-height: 156px;
    max-width: 100%;
    display: block;
  }
  dialog {
    border: none;
    padding: 12px;
    border-radius: 10px;
    max-width: 95vw;
    max-height: 95vh;
  }
  dialog::backdrop {
    background: #09162bad;
  }
  dialog img {
    display: block;
    max-width: 88vw;
    max-height: 80vh;
    object-fit: contain;
  }
</style>
