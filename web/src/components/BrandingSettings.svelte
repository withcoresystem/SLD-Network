<script lang="ts">
  import {
    Button,
    FileUploaderButton,
    PageHeader,
    TextArea,
    TextInput,
    Tile,
  } from 'carbon-components-svelte'
  import { api, ApiError } from '../lib/api'
  import type { Branding } from '../lib/types'
  import { pushToast } from '../lib/toast'

  let { branding, onupdated }: { branding: Branding; onupdated: () => Promise<void> } = $props()
  // svelte-ignore state_referenced_locally
  let form = $state<Branding>({ ...branding })
  let busy = $state(false)
  let uploadBusy = $state<'logo' | 'favicon' | ''>('')
  let error = $state('')
  let ok = $state('')
  $effect(() => { if (error) pushToast('error', 'Branding error', error) })
  $effect(() => { if (ok) pushToast('success', 'Saved', ok) })


  async function save(event: SubmitEvent) {
    event.preventDefault()
    busy = true
    error = ''
    ok = ''
    try {
      form = await api.updateBranding(form)
      await onupdated()
      ok = 'Branding saved.'
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      busy = false
    }
  }

  async function upload(kind: 'logo' | 'favicon', files: readonly File[]) {
    const file = files[0]
    if (!file) return
    uploadBusy = kind
    error = ''
    ok = ''
    try {
      form = await api.uploadBranding(kind, file)
      await onupdated()
      ok = `${kind === 'logo' ? 'Logo' : 'Favicon'} updated.`
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      uploadBusy = ''
    }
  }
</script>

<PageHeader title="Branding" subtitle="Make SLD-Network feel like your company’s internal tool." />

<div class="branding-grid">
    <div>
      <form onsubmit={save}>
        <Tile>
          <div class="form-tile">
          <TextInput labelText="Display name" bind:value={form.displayName} />
          <TextInput labelText="Legal name" bind:value={form.legalName} />
          <TextArea labelText="Login message" bind:value={form.loginMessage} rows={3} />
          <TextInput labelText="Support email" type="email" bind:value={form.supportEmail} />
          <div class="form-actions">
            <Button type="submit" disabled={busy}>{busy ? 'Saving…' : 'Save branding'}</Button>
          </div>
          </div>
        </Tile>
      </form>
    </div>

    <div>
      <Tile>
        <div class="asset-tile">
        <h2>Assets</h2>
        <p class="hint">PNG or SVG. SVG is sanitized before storage.</p>
        <div class="asset-grid">
          <div class="asset-box">
            <span class="asset-label">Logo</span>
            <div class="asset-preview">
              {#if form.logoUrl}
                <img src={form.logoUrl} alt="Logo" />
              {:else}
                <span class="hint">No logo</span>
              {/if}
            </div>
            <FileUploaderButton
              labelText={uploadBusy === 'logo' ? 'Uploading…' : 'Upload logo'}
              kind="tertiary"
              size="default"
              accept={['image/png', 'image/svg+xml']}
              disabled={uploadBusy !== ''}
              on:change={(event) => upload('logo', event.detail)}
            />
          </div>

          <div class="asset-box">
            <span class="asset-label">Favicon</span>
            <div class="asset-preview favicon">
              {#if form.faviconUrl}
                <img src={form.faviconUrl} alt="Favicon" />
              {:else}
                <span class="hint">No favicon</span>
              {/if}
            </div>
            <FileUploaderButton
              labelText={uploadBusy === 'favicon' ? 'Uploading…' : 'Upload favicon'}
              kind="tertiary"
              size="default"
              accept={['image/png', 'image/svg+xml']}
              disabled={uploadBusy !== ''}
              on:change={(event) => upload('favicon', event.detail)}
            />
          </div>
        </div>

        <div class="brand-preview">
          <div class="brand-mark">
            {#if form.logoUrl}<img class="brand-logo" src={form.logoUrl} alt="" />{/if}
            <span>{form.displayName || 'SLD-Network'}</span>
          </div>
          <p>{form.loginMessage || 'Preview of the branded login experience.'}</p>
        </div>
        </div>
      </Tile>
    </div>
</div>

<style>
  .branding-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 1.5rem;
    align-items: stretch;
  }
  .branding-grid > div {
    display: flex;
    min-width: 0;
  }
  .branding-grid > div > form {
    display: flex;
    flex: 1;
    min-width: 0;
  }
  .branding-grid > div > :global(.bx--tile),
  .branding-grid > div > form > :global(.bx--tile) {
    width: 100%;
    height: 100%;
  }
  .form-tile {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  .form-actions {
    display: flex;
    justify-content: flex-end;
  }
  .asset-box :global(.bx--btn) {
    width: 100%;
    max-width: none;
  }
  .asset-tile h2 {
    margin-bottom: 0.25rem;
  }
  .hint {
    margin: 0;
    color: var(--cds-text-secondary, #525252);
    font-size: 0.75rem;
    line-height: 1.4;
  }
  .asset-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 1rem;
    margin: 1rem 0;
  }
  .asset-box {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .asset-label {
    color: var(--cds-text-secondary, #525252);
    font-size: 0.75rem;
  }
  .asset-preview {
    height: 7rem;
    display: grid;
    place-items: center;
    background: #fff;
    border: 1px dashed #8d8d8d;
  }
  .asset-preview img {
    max-width: 90%;
    max-height: 5.5rem;
    object-fit: contain;
  }
  .asset-preview.favicon img {
    max-width: 3.5rem;
    max-height: 3.5rem;
  }
  .asset-tile {
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  .brand-preview {
    margin-top: auto;
    padding: 1.5rem;
    background: #161616;
    color: #f4f4f4;
  }
  .brand-preview .brand-mark {
    color: #fff;
    font-weight: 600;
    font-size: 1rem;
  }
  .brand-preview .brand-logo {
    width: 2rem;
    height: 2rem;
    object-fit: contain;
    filter: brightness(0) invert(1);
  }
  .brand-preview p {
    margin: 1rem 0 0;
    color: #c6c6c6;
    font-size: 0.875rem;
  }
  @media (max-width: 66rem) {
    .branding-grid { grid-template-columns: 1fr; }
  }
  @media (max-width: 42rem) {
    .asset-grid { grid-template-columns: 1fr; }
  }
</style>
