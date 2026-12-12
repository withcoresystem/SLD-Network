<script lang="ts">
  import { onMount } from 'svelte'
  import { api, ApiError } from '../lib/api'
  import type { Connector, Printer, TemplateDoc, TemplateSummary, TemplateVersion, User } from '../lib/types'
  import KonvaEditor from './KonvaEditor.svelte'
  import { pushToast } from '../lib/toast'

  let { templateId, permissions = [], user, onlogout, onback }: {
    templateId: string
    permissions?: string[]
    user?: User
    onlogout?: () => void
    onback: () => void
  } = $props()

  let template = $state<TemplateSummary | null>(null)
  let doc = $state<TemplateDoc | null>(null)
  let revision = $state(0)
  let baseVersion = $state(0)
  let loading = $state(true)
  let error = $state('')
  $effect(() => { if (error) pushToast('error', 'Designer error', error) })

  let saveState = $state<'idle' | 'dirty' | 'saving' | 'saved'>('idle')
  let saveTimer: ReturnType<typeof setTimeout> | undefined
  let pendingThumbnail = $state('')
  let publishing = $state(false)
  let previewing = $state(false)
  let previewSrc = $state('')
  let previewError = $state('')
  let previewLoading = $state(false)
  let editorKey = $state(0)
  let versionsOpen = $state(false)
  let versionsBusy = $state(false)
  let versionError = $state('')
  let versions = $state<TemplateVersion[]>([])
  let restoring = $state(0)
  let printOpen = $state(false)
  let printLoading = $state(false)
  let printBusy = $state(false)
  let printError = $state('')
  let printMessage = $state('')
  let printers = $state<Printer[]>([])
  let connectors = $state<Connector[]>([])
  let printPrinterId = $state('')
  let printConnectorId = $state('')
  let printCopies = $state(1)
  let printLimit = $state(100)
  let printQuery = $state('')
  const canPrint = $derived(permissions.includes('print.submit'))
  const initials = $derived.by(() => {
    const name = user?.displayName || user?.username || '?'
    return name.split(/\s+/).map((part) => part[0]).join('').slice(0, 2).toUpperCase()
  })

  function describeError(err: unknown): string {
    if (err instanceof ApiError) return err.message
    if (err instanceof TypeError && /fetch/i.test(err.message)) return 'Server connection lost. Check the server and try again.'
    return String(err)
  }

  function defaultDoc(name: string): TemplateDoc {
    return {
      schemaVersion: 2,
      name,
      size: { widthMm: 100, heightMm: 150 },
      dpi: 203,
      layout: {
        media: 'custom',
        orientation: 'portrait',
        mediaWidthMm: 100,
        mediaHeightMm: 150,
        margin: { top: 0, right: 0, bottom: 0, left: 0 },
        columns: 1,
        rows: 1,
      },
      elements: [],
    }
  }

  async function load() {
    loading = true
    error = ''
    try {
      template = await api.getTemplate(templateId)
      baseVersion = template.latestVersion
      try {
        const draft = await api.getDraft(templateId)
        revision = draft.revision
        baseVersion = draft.baseVersion
        doc = draft.content as TemplateDoc
      } catch (err) {
        if (err instanceof ApiError && err.status === 404) {
          if (template.latestVersion > 0) {
            const version = await api.getVersion(templateId, template.latestVersion)
            doc = version.content as TemplateDoc
            revision = 0
            baseVersion = template.latestVersion
          } else {
            doc = defaultDoc(template.name)
            const draft = await api.saveDraft(templateId, doc, 0, template.latestVersion)
            revision = draft.revision
            baseVersion = draft.baseVersion
          }
        } else {
          throw err
        }
      }
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      loading = false
    }
  }

  function onDocumentChange(next: TemplateDoc) {
    doc = next
    scheduleSave()
  }

  function onThumbnail(dataUrl: string) {
    pendingThumbnail = dataUrl
  }

  function scheduleSave() {
    saveState = 'dirty'
    if (saveTimer) clearTimeout(saveTimer)
    saveTimer = setTimeout(() => saveNow(), 900)
  }

  async function saveNow(): Promise<boolean> {
    if (!template || !doc || template.status === 'archived') return false
    if (saveTimer) {
      clearTimeout(saveTimer)
      saveTimer = undefined
    }
    saveState = 'saving'
    error = ''
    try {
      const draft = await api.saveDraft(templateId, doc, revision, baseVersion)
      revision = draft.revision
      baseVersion = draft.baseVersion
      saveState = 'saved'
      if (pendingThumbnail) {
        const blob = dataURLToBlob(pendingThumbnail)
        pendingThumbnail = ''
        try {
          await api.uploadTemplateThumbnail(templateId, blob)
        } catch (err) {
          error = `Draft saved, but thumbnail upload failed: ${err instanceof ApiError ? err.message : String(err)}`
        }
      }
      return true
    } catch (err) {
      saveState = 'dirty'
      error = describeError(err)
      return false
    }
  }

  async function openPreview() {
    if (!template || !doc) return
    previewError = ''
    if (!(await saveNow())) return
    previewing = true
    previewSrc = ''
    previewLoading = true
    try {
      previewSrc = `/api/v1/templates/${templateId}/preview.png?draft=1&r=${Date.now()}`
    } catch (err) {
      previewLoading = false
      previewError = describeError(err)
    }
  }

  function closePreview() {
    previewing = false
    previewSrc = ''
    previewError = ''
    previewLoading = false
  }

  async function openVersions() {
    if (!template) return
    versionsOpen = true
    versionsBusy = true
    versionError = ''
    try {
      versions = (await api.listVersions(templateId)).items
    } catch (err) {
      versionError = err instanceof ApiError ? err.message : String(err)
    } finally {
      versionsBusy = false
    }
  }

  function closeVersions() {
    versionsOpen = false
    versionError = ''
  }

  async function restoreVersion(version: TemplateVersion) {
    if (!template) return
    if (!window.confirm(`Replace the current draft with v${version.version}?`)) return
    restoring = version.version
    versionError = ''
    try {
      const draft = await api.restoreVersion(templateId, version.version)
      doc = draft.content as TemplateDoc
      revision = draft.revision
      baseVersion = draft.baseVersion
      editorKey++
      saveState = 'saved'
      versionsOpen = false
    } catch (err) {
      versionError = err instanceof ApiError ? err.message : String(err)
    } finally {
      restoring = 0
    }
  }

  function formatDate(value: string) {
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
  }

  function downloadDraft() {
    window.location.assign(api.exportURL(templateId, { draft: true }))
  }

  async function publish() {
    if (!template || !doc) return
    publishing = true
    error = ''
    try {
      if (!(await saveNow())) return
      const version = await api.publishDraft(templateId, 'Published from designer')
      template = { ...template, latestVersion: version.version, status: 'published', draftRevision: 0 }
      revision = 0
      baseVersion = version.version
      saveState = 'saved'
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      publishing = false
    }
  }

  async function openPrint() {
    printOpen = true
    printError = ''
    printMessage = ''
    printLoading = true
    try {
      const [printerList, connectorList] = await Promise.all([
        permissions.includes('printer.read') ? api.listPrinters() : Promise.resolve({ items: [] }),
        permissions.includes('connector.read') ? api.listConnectors() : Promise.resolve({ items: [] }),
      ])
      printers = printerList.items
      connectors = connectorList.items
      if (!printPrinterId && printers.length) printPrinterId = printers[0].id
      if (!printConnectorId && connectors.length) {
        printConnectorId = connectors[0].id
        printQuery = connectors[0].query || ''
      }
    } catch (err) {
      printError = err instanceof ApiError ? err.message : String(err)
    } finally {
      printLoading = false
    }
  }

  function closePrint() {
    printOpen = false
    printError = ''
    printMessage = ''
  }

  function onPrintConnectorChange() {
    const connector = connectors.find((item) => item.id === printConnectorId)
    printQuery = connector?.query || ''
  }

  async function submitPrint() {
    if (!template || !doc || !printPrinterId) {
      printError = 'Choose a printer first.'
      return
    }
    printBusy = true
    printError = ''
    printMessage = ''
    try {
      if (!(await saveNow())) return
      if (printConnectorId) {
        const batch = await api.printConnector(printConnectorId, {
          templateId,
          printerId: printPrinterId,
          copies: printCopies,
          limit: printLimit,
          query: printQuery,
        })
        printMessage = `Batch ${batch.name} queued: ${batch.total} label(s).`
      } else {
        if (!template.latestVersion) {
          printError = 'Publish the template before using a direct print job, or choose a connector.'
          return
        }
        const job = await api.createPrintJob({
          templateId,
          version: template.latestVersion,
          printerId: printPrinterId,
          copies: printCopies,
        })
        printMessage = `Print job ${job.id} queued.`
      }
    } catch (err) {
      printError = err instanceof ApiError ? err.message : String(err)
    } finally {
      printBusy = false
    }
  }

  function dataURLToBlob(dataUrl: string): Blob {
    const comma = dataUrl.indexOf(',')
    const meta = dataUrl.slice(0, comma)
    const raw = dataUrl.slice(comma + 1)
    const mime = meta.match(/data:([^;]+)/)?.[1] || 'image/png'
    const binary = atob(raw)
    const bytes = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
    return new Blob([bytes], { type: mime })
  }

  onMount(load)
</script>

<div class="app-shell" style="grid-template-columns:minmax(0,1fr)">
  <main class="main">
    <header class="topbar">
      <div class="row">
        <button class="icon-btn" onclick={onback} title="Back to templates">←</button>
        <div>
          <h2>{template?.name || 'Designer'}</h2>
          <span class="small muted">
            {#if template}
              {template.status} · {template.latestVersion ? `v${template.latestVersion}` : 'draft'} · r{revision || '—'}
              {#if doc} · {doc.size.widthMm} × {doc.size.heightMm} mm · {doc.dpi || 203} dpi{/if}
            {:else}
              Loading…
            {/if}
          </span>
        </div>
      </div>
      <div class="row">
        <span class="save-state {saveState}">
          {#if saveState === 'saving'}Saving…{:else if saveState === 'saved'}Saved{:else if saveState === 'dirty'}Unsaved changes{:else}Ready{/if}
        </span>
        {#if canPrint}
          <button class="btn" onclick={openPrint} disabled={!template || !doc || printLoading}>Print</button>
        {/if}
        <button class="btn" onclick={openVersions} disabled={!template || versionsBusy}>Versions</button>
        <button class="btn" onclick={saveNow} disabled={!template || !doc || template.status === 'archived'}>Save draft</button>
        <button class="btn primary" onclick={publish} disabled={!template || !doc || publishing || template.status === 'archived'}>
          {publishing ? 'Publishing…' : 'Publish'}
        </button>
        {#if user}
          <details class="account-menu">
            <summary class="topbar-account" title={user.displayName || user.username}>
              <span class="avatar">{initials}</span>
            </summary>
            <div class="account-popover">
              <strong>{user.displayName || user.username}</strong>
              <span>@{user.username}</span>
              <span>{user.roles.map((role) => role.name).join(' · ') || user.primaryRole || 'User'}</span>
              {#if onlogout}<button class="btn ghost" style="width:100%;margin-top:8px" onclick={onlogout}>Sign out</button>{/if}
            </div>
          </details>
        {/if}
      </div>
    </header>
    <div class="content">
      {#if loading}
        <div class="empty">Loading designer…</div>
      {:else if !template || !doc}
        <div class="empty">Template not found.</div>
      {:else}
        {#key editorKey}
          <KonvaEditor
            doc={doc}
            templateId={templateId}
            permissions={permissions}
            previewing={previewing}
            onpreview={openPreview}
            onchange={onDocumentChange}
            onthumbnail={onThumbnail}
            onerror={(message) => (error = message)}
          />
        {/key}
      {/if}
    </div>
  </main>
</div>

<svelte:window onkeydown={(e) => {
  if (e.key !== 'Escape') return
  if (previewing) closePreview()
  if (versionsOpen) closeVersions()
}} />

{#if previewing}
  <div class="preview-layer">
    <button class="preview-backdrop" aria-label="Close preview" onclick={closePreview}></button>
    <div class="preview-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Server preview">
      <div class="spread" style="margin-bottom:10px">
        <div>
          <strong>Preview</strong>
          <div class="small muted">Canonical render from the saved draft</div>
        </div>
        <button class="icon-btn" onclick={closePreview} title="Close">×</button>
      </div>
      {#if previewError}
        <div class="error-box">{previewError}</div>
      {:else if previewSrc}
        <div class="preview-canvas">
          <img src={previewSrc} alt="Server-rendered label preview" onload={() => (previewLoading = false)} onerror={() => { previewLoading = false; previewError = 'Could not load preview image. Check the server render log.' }} />
          {#if previewLoading}<div class="preview-loading">Rendering…</div>{/if}
        </div>
      {:else}
        <div class="empty">Rendering…</div>
      {/if}
    </div>
  </div>
{/if}

{#if printOpen}
  <div class="preview-layer">
    <button class="preview-backdrop" aria-label="Close print" onclick={closePrint}></button>
    <div class="preview-modal print-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Print template">
      <div class="spread" style="margin-bottom:12px">
        <div>
          <strong>Print template</strong>
          <div class="small muted">Queue a direct job or print one label per connector row.</div>
        </div>
        <button class="icon-btn" onclick={closePrint} title="Close">×</button>
      </div>
      {#if printError}<div class="error-box" style="margin-bottom:10px">{printError}</div>{/if}
      {#if printMessage}<div class="success-box" style="margin-bottom:10px">{printMessage}</div>{/if}
      {#if printLoading}
        <div class="empty">Loading printers and connectors…</div>
      {:else}
        <div class="print-form">
          <label class="field"><span>Printer</span>
            <select class="select" bind:value={printPrinterId}>
              {#if printers.length === 0}<option value="">No printers available</option>{/if}
              {#each printers as printer}<option value={printer.id}>{printer.name} · {printer.protocol} · {printer.mode}</option>{/each}
            </select>
          </label>
          <label class="field"><span>Data source</span>
            <select class="select" bind:value={printConnectorId} onchange={onPrintConnectorChange}>
              <option value="">Direct job (published version)</option>
              {#each connectors as connector}<option value={connector.id}>{connector.name} · {connector.kind}</option>{/each}
            </select>
          </label>
          {#if printConnectorId}
            <label class="field"><span>Query</span><textarea class="textarea mono" rows="3" bind:value={printQuery}></textarea></label>
            <label class="field"><span>Maximum rows</span><input class="input" type="number" min="1" max="5000" bind:value={printLimit} /></label>
          {/if}
          <label class="field"><span>Copies per record</span><input class="input" type="number" min="1" max="100" bind:value={printCopies} /></label>
          <p class="small muted">
            {#if printConnectorId}
              Each connector row becomes one label. Serial, date and <span class="mono">{'{'}{'{'}code{'}'}{'}'}</span> tokens advance per row.
            {:else}
              The published version is printed as a single job. Use a connector to bind data and numbering.
            {/if}
          </p>
        </div>
      {/if}
      <div class="row" style="justify-content:flex-end;margin-top:14px">
        <button class="btn" onclick={closePrint}>Close</button>
        <button class="btn primary" onclick={submitPrint} disabled={printBusy || printLoading || !printPrinterId}>{printBusy ? 'Queueing…' : 'Queue print'}</button>
      </div>
    </div>
  </div>
{/if}

{#if versionsOpen}
  <div class="preview-layer">
    <button class="preview-backdrop" aria-label="Close versions" onclick={closeVersions}></button>
    <div class="preview-modal versions-modal" role="dialog" tabindex="-1" aria-modal="true" aria-label="Version history">
      <div class="spread" style="margin-bottom:12px">
        <div>
          <strong>Version history</strong>
          <div class="small muted">{template?.name || ''}</div>
        </div>
        <button class="icon-btn" onclick={closeVersions} title="Close">×</button>
      </div>
      {#if versionError}<div class="error-box" style="margin-bottom:10px">{versionError}</div>{/if}
      {#if versionsBusy}
        <div class="empty">Loading versions…</div>
      {:else if versions.length === 0}
        <div class="empty">
          <strong>No published versions yet</strong>
          <p class="small">Publish the draft to create the first immutable version.</p>
        </div>
      {:else}
        <div class="version-list">
          {#each versions as version}
            <article class="version-card">
              <div class="version-preview">
                <img
                  src={`/api/v1/templates/${templateId}/preview.png?version=${version.version}&dpi=96`}
                  alt={`Version ${version.version} preview`}
                  loading="lazy"
                  decoding="async"
                />
              </div>
              <div class="version-body">
                <div class="spread">
                  <strong>v{version.version}</strong>
                  <span class="small muted">{formatDate(version.publishedAt)}</span>
                </div>
                <p class="small" style="margin:6px 0 10px">{version.changelog || 'No changelog.'}</p>
                <div class="row">
                  <button class="btn" disabled={restoring > 0} onclick={() => restoreVersion(version)}>
                    {restoring === version.version ? 'Restoring…' : 'Restore to draft'}
                  </button>
                  <a class="btn" style="text-decoration:none" href={api.exportURL(templateId, { version: version.version })} download>
                    Download .sld
                  </a>
                </div>
              </div>
            </article>
          {/each}
        </div>
      {/if}
    </div>
  </div>
{/if}

<style>
  .app-shell {
    min-height: 100vh;
    display: grid;
  }
  .main {
    min-width: 0;
    display: flex;
    flex-direction: column;
    background: var(--cds-background, #f4f4f4);
  }
  .topbar {
    height: 3rem;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    padding: 0 1rem;
    background: #161616;
    color: #f4f4f4;
    border-bottom: 1px solid #393939;
    position: sticky;
    top: 0;
    z-index: 20;
  }
  .topbar h2 {
    margin: 0;
    color: #f4f4f4;
    font-size: 0.875rem;
    font-weight: 600;
  }
  .topbar .small.muted { color: #c6c6c6; }
  .topbar .btn {
    height: 2rem;
    padding: 0 0.75rem;
    border-color: #78a9ff;
    color: #78a9ff;
    font-size: 0.75rem;
  }
  .topbar .btn:hover { background: #78a9ff; color: #161616; }
  .topbar .btn.primary { background: #0f62fe; border-color: #0f62fe; color: #fff; }
  .topbar .btn.primary:hover { background: #0050e6; border-color: #0050e6; }
  .topbar .btn.ghost { border-color: transparent; color: #78a9ff; }
  .topbar .icon-btn { height: 2rem; width: 2rem; color: #f4f4f4; border-color: #393939; }
  .topbar .account-menu { position: relative; }
  .topbar .account-menu summary { list-style: none; cursor: pointer; }
  .topbar .account-menu summary::-webkit-details-marker { display: none; }
  .topbar-account {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 2rem;
    height: 2rem;
    border-radius: 50%;
    border: 1px solid #393939;
    background: #262626;
  }
  .topbar .avatar {
    width: 1.5rem;
    height: 1.5rem;
    border-radius: 50%;
    background: #0f62fe;
    color: #fff;
    display: grid;
    place-items: center;
    font-size: 0.625rem;
    font-weight: 600;
  }
  .account-popover {
    position: absolute;
    right: 0;
    top: calc(100% + 0.5rem);
    width: 13rem;
    z-index: 80;
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    padding: 0.75rem;
    background: #262626;
    color: #f4f4f4;
    border: 1px solid #393939;
    box-shadow: 0 4px 16px rgba(0, 0, 0, .3);
  }
  .account-popover span {
    color: #c6c6c6;
    font-size: 0.75rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .content {
    padding: 1rem;
    flex: 1;
  }
  .preview-layer {
    position: fixed; inset: 0; z-index: 900; display: flex;
    align-items: center; justify-content: center; padding: 24px;
  }
  .preview-backdrop {
    position: absolute; inset: 0; border: 0; padding: 0; margin: 0;
    background: rgba(15, 23, 42, .55); cursor: default;
  }
  .preview-modal {
    position: relative; z-index: 1; background: #fff; border-radius: 0; padding: 18px; width: min(680px, 100%);
    max-height: calc(100vh - 48px); overflow: auto; box-shadow: 0 4px 16px rgba(0, 0, 0, .25);
  }
  .preview-canvas {
    display: flex; align-items: center; justify-content: center; padding: 18px;
    background: #f4f4f4; border: 1px solid #e0e0e0; border-radius: 0;
    position: relative; min-height: 120px;
  }
  .preview-loading {
    position: absolute; inset: 0; display: grid; place-items: center;
    background: rgba(244,244,244,.85); color: var(--muted); font-size: 12px; border-radius: 0;
  }
  .preview-canvas img { max-width: 100%; max-height: 70vh; display: block; background: #fff; box-shadow: 0 6px 18px rgba(15, 23, 42, .14); }
  .versions-modal { width: min(820px, 100%); }
  .print-modal { width: min(620px, 100%); }
  .print-form { display: flex; flex-direction: column; gap: 10px; }
  .success-box { padding: 8px 10px; border-radius: 0; background: #defbe6; color: #0e6027; border: 1px solid #a7f0ba; border-left: 3px solid #24a148; font-size: 12px; }
  .version-list { display: flex; flex-direction: column; gap: 12px; }
  .version-card {
    display: grid; grid-template-columns: 118px minmax(0, 1fr); gap: 14px;
    border: 1px solid #e0e0e0; border-radius: 0; padding: 10px;
  }
  .version-preview {
    display: flex; align-items: center; justify-content: center; background: #f4f4f4;
    border-radius: 0; min-height: 100px; padding: 6px;
  }
  .version-preview img { max-width: 100%; max-height: 150px; display: block; background: #fff; box-shadow: 0 3px 10px rgba(15, 23, 42, .12); }
  .version-body { min-width: 0; }
  @media (max-width: 620px) {
    .version-card { grid-template-columns: 1fr; }
    .version-preview img { max-height: 220px; }
  }
</style>
