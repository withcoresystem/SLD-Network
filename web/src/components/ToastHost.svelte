<script lang="ts">
  import { dismissToast, toasts } from '../lib/toast'
</script>

<div class="toast-host" aria-live="polite" aria-atomic="false">
  {#each $toasts as toast (toast.id)}
    <div class="viewport-toast toast-{toast.kind}" role="status">
      <div class="toast-copy">
        {#if toast.title}<strong>{toast.title}</strong>{/if}
        <p>{toast.message}</p>
      </div>
      <button type="button" class="toast-close" aria-label="Dismiss notification" onclick={() => dismissToast(toast.id)}>×</button>
    </div>
  {/each}
</div>

<style>
  .toast-host {
    position: fixed;
    top: 3.5rem;
    right: 1rem;
    z-index: 10000;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    width: min(420px, calc(100vw - 2rem));
    pointer-events: none;
  }
  .viewport-toast {
    display: flex;
    align-items: flex-start;
    gap: 0.75rem;
    padding: 0.75rem 0.875rem;
    background: #fff;
    border: 1px solid #e0e0e0;
    border-left: 4px solid #0f62fe;
    box-shadow: 0 4px 14px rgba(22, 22, 22, 0.16);
    color: #161616;
    pointer-events: auto;
  }
  .viewport-toast.toast-success { border-left-color: #24a148; }
  .viewport-toast.toast-error { border-left-color: #da1e28; }
  .viewport-toast.toast-warning { border-left-color: #f1c21b; }
  .viewport-toast.toast-info { border-left-color: #0f62fe; }
  .toast-copy { flex: 1; min-width: 0; }
  .toast-copy strong { display: block; font-size: 0.8125rem; font-weight: 600; margin-bottom: 0.125rem; }
  .toast-copy p { margin: 0; font-size: 0.8125rem; line-height: 1.35; overflow-wrap: anywhere; }
  .toast-close {
    flex: 0 0 auto;
    border: 0;
    background: transparent;
    color: #525252;
    font-size: 1.25rem;
    line-height: 1;
    padding: 0;
    cursor: pointer;
  }
  .toast-close:hover { color: #161616; }
  @media (max-width: 42rem) {
    .toast-host { top: 0.75rem; right: 0.75rem; left: 0.75rem; width: auto; }
  }
</style>
