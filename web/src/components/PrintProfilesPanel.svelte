<script lang="ts">
  import { Button } from 'carbon-components-svelte'
  import { dismissable } from '../lib/dismissable'
  import TablePager from './TablePager.svelte'
  import { onMount } from 'svelte'
  import { api, ApiError } from '../lib/api'
  import { namedQueryParams } from '../lib/query-params'
  import type { Connector, ConnectorPreview, FieldFormat, Printer, PrintProfile, TemplateFolder, TemplateSummary } from '../lib/types'
  import { pushToast } from '../lib/toast'

  let {
    permissions,
    templates,
    printers,
    connectors,
    folders,
  }: {
    permissions: string[]
    templates: TemplateSummary[]
    printers: Printer[]
    connectors: Connector[]
    folders: TemplateFolder[]
  } = $props()

  const canManage = $derived(permissions.includes('print.manage'))
  const canPrint = $derived(permissions.includes('print.submit'))
  const canPreview = $derived(permissions.includes('dataset.preview'))

  let profiles = $state<PrintProfile[]>([])
  let profilePage = $state(1)
  const profilePageSize = 50
  const pagedProfiles = $derived(profiles.slice((profilePage - 1) * profilePageSize, profilePage * profilePageSize))
  let loading = $state(true)
  let error = $state('')
  let notice = $state('')
  $effect(() => { if (error) pushToast('error', 'Print profile error', error) })
  $effect(() => { if (notice) pushToast('success', 'Print profile', notice) })


  let editorOpen = $state(false)
  let editing = $state<PrintProfile | null>(null)
  let saving = $state(false)
  let formError = $state('')
  let form = $state({
    name: '', description: '', connectorId: '', query: '', params: {} as Record<string, string>,
    templateId: '', printerId: '', copies: 1, rowLimit: 100, mode: 'per_row', enabled: true, folderId: '',
    formats: {} as Record<string, FieldFormat>,
  })

  let previewing = $state(false)
  let previewError = $state('')
  let preview = $state<ConnectorPreview | null>(null)

  let runOpen = $state(false)
  let runProfile = $state<PrintProfile | null>(null)
  let runParams = $state<Record<string, string>>({})
  let runCopies = $state(1)
  let running = $state(false)
  let runError = $state('')

  const enabledPrinters = $derived(printers.filter((p) => p.enabled))
  const selectedConnector = $derived(connectors.find((item) => item.id === form.connectorId))
  const formParamNames = $derived(
    selectedConnector && isSQL(selectedConnector.kind) ? namedQueryParams(form.query) : [],
  )
  const runConnector = $derived(connectors.find((item) => item.id === runProfile?.connectorId))
  const runParamNames = $derived(
    runConnector && isSQL(runConnector.kind) ? namedQueryParams(runProfile?.query || '') : [],
  )

  function isSQL(kind: string) {
    return ['postgres', 'postgresql', 'mysql', 'mariadb', 'sqlserver', 'mssql', 'sqlite', 'sqlite3'].includes(kind)
  }

  function message(err: unknown) {
    return err instanceof ApiError ? err.message : err instanceof Error ? err.message : String(err)
  }

  function formatDate(value?: string) {
    if (!value) return '—'
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
  }

  function modeLabel(value: string) {
    return value === 'first_row' ? 'One label from first row' : 'One label per row'
  }

  async function loadProfiles() {
    loading = true
    error = ''
    try {
      profiles = (await api.listPrintProfiles()).items
    } catch (err) {
      error = message(err)
    } finally {
      loading = false
    }
  }

  function defaultForm() {
    const connector = connectors[0]
    return {
      name: '', description: '', connectorId: connector?.id || '',
      query: connector?.query || '', params: {} as Record<string, string>,
      templateId: templates[0]?.id || '', printerId: enabledPrinters[0]?.id || '',
      copies: 1, rowLimit: 100, mode: 'per_row', enabled: true, folderId: '',
      formats: {} as Record<string, FieldFormat>,
    }
  }

  function openNew() {
    editing = null
    formError = ''
    preview = null
    previewError = ''
    form = defaultForm()
    editorOpen = true
  }

  function openEdit(profile: PrintProfile) {
    editing = profile
    formError = ''
    preview = null
    previewError = ''
    form = {
      name: profile.name, description: profile.description || '', connectorId: profile.connectorId,
      query: profile.query || '', params: { ...(profile.params || {}) },
      templateId: profile.templateId, printerId: profile.printerId, copies: profile.copies,
      rowLimit: profile.rowLimit, mode: profile.mode || 'per_row', enabled: profile.enabled,
      folderId: profile.folderId || '', formats: { ...(profile.formats || {}) },
    }
    editorOpen = true
  }

  function changeConnector(id: string) {
    form.connectorId = id
    const connector = connectors.find((item) => item.id === id)
    form.query = connector?.query || ''
    form.params = {}
    form.rowLimit = Math.min(connector?.queryLimit || 100, 5000)
    preview = null
    previewError = ''
  }

  function formatColumns(): string[] {
    const fromPreview = preview?.columns.map((column) => column.name) || []
    return [...new Set([...fromPreview, ...Object.keys(form.formats || {})])]
  }

  function formatFor(column: string): FieldFormat {
    return form.formats[column] || { type: 'string' }
  }

  function updateFormat(column: string, patch: Partial<FieldFormat>) {
    form.formats = {
      ...form.formats,
      [column]: { ...formatFor(column), ...patch },
    }
  }

  function setFormatType(column: string, type: string) {
    const current = formatFor(column)
    form.formats = { ...form.formats, [column]: { ...current, type: type as FieldFormat['type'] } }
  }

  function clearFormat(column: string) {
    const next = { ...form.formats }
    delete next[column]
    form.formats = next
  }

  function setConcatFields(column: string, value: string) {
    updateFormat(column, { fields: value.split(',').map((item) => item.trim()).filter(Boolean) })
  }

  function numberOrUndefined(value: string): number | undefined {
    if (value.trim() === '') return undefined
    const parsed = Number(value)
    return Number.isFinite(parsed) ? parsed : undefined
  }

  function formatSummary(column: string): string {
    const spec = form.formats[column]
    if (!spec || (!spec.type && Object.keys(spec).length === 0)) return 'raw'
    const type = spec.type || 'string'
    if (type === 'number') return `number${spec.decimals != null ? ` · ${spec.decimals} decimals` : ''}`
    if (type === 'date') return `date${spec.dateFormat ? ` · ${spec.dateFormat}` : ''}`
    if (type === 'boolean') return 'boolean labels'
    if (type === 'concat') return `concat · ${(spec.fields || []).join(' + ')}`
    return `string${spec.case ? ` · ${spec.case}` : ''}${spec.prefix ? ` · ${spec.prefix}…` : ''}`
  }

  function cleanParams() {
    const out: Record<string, string> = {}
    for (const name of formParamNames) out[name] = form.params[name] || ''
    return out
  }

  async function saveProfile(event: SubmitEvent) {
    event.preventDefault()
    saving = true
    formError = ''
    try {
      const body = {
        ...form,
        templateVersion: 0,
        params: cleanParams(),
        formats: form.formats,
      }
      const saved = editing
        ? await api.updatePrintProfile(editing.id, body)
        : await api.createPrintProfile(body)
      editorOpen = false
      await loadProfiles()
      notice = `Profile “${saved.name}” saved.`
    } catch (err) {
      formError = message(err)
    } finally {
      saving = false
    }
  }

  async function previewQuery() {
    if (!form.connectorId) return
    const connector = connectors.find((item) => item.id === form.connectorId)
    previewing = true
    previewError = ''
    preview = null
    try {
      preview = await api.previewSavedConnector(form.connectorId, {
        query: form.query, limit: Math.min(form.rowLimit || 50, 50), params: cleanParams(),
        formats: form.formats, fieldMap: connector?.fieldMap || {},
      })
    } catch (err) {
      previewError = message(err)
    } finally {
      previewing = false
    }
  }

  async function toggleProfile(profile: PrintProfile) {
    error = ''
    notice = ''
    try {
      const body = {
        name: profile.name, description: profile.description || '', connectorId: profile.connectorId,
        query: profile.query || '', params: profile.params || {}, templateId: profile.templateId,
        templateVersion: profile.templateVersion, printerId: profile.printerId,
        copies: profile.copies, rowLimit: profile.rowLimit, mode: profile.mode,
        enabled: !profile.enabled, folderId: profile.folderId || '',
      }
      await api.updatePrintProfile(profile.id, body)
      await loadProfiles()
      notice = `Profile “${profile.name}” ${profile.enabled ? 'paused' : 'enabled'}.`
    } catch (err) {
      error = message(err)
    }
  }

  async function deleteProfile(profile: PrintProfile) {
    if (!window.confirm(`Delete print profile “${profile.name}”? Schedules using it will fail until edited.`)) return
    error = ''
    notice = ''
    try {
      await api.deletePrintProfile(profile.id)
      await loadProfiles()
      notice = `Profile “${profile.name}” deleted.`
    } catch (err) {
      error = message(err)
    }
  }

  function paramsForProfile(profile: PrintProfile) {
    const connector = connectors.find((item) => item.id === profile.connectorId)
    const names = connector && isSQL(connector.kind) ? namedQueryParams(profile.query || '') : []
    const out: Record<string, string> = {}
    for (const name of names) out[name] = profile.params?.[name] || ''
    return out
  }

  function openRun(profile: PrintProfile) {
    runProfile = profile
    runParams = paramsForProfile(profile)
    runCopies = profile.copies
    runError = ''
    runOpen = true
  }

  async function runNow(event: SubmitEvent) {
    event.preventDefault()
    if (!runProfile) return
    running = true
    runError = ''
    try {
      const batch = await api.printPrintProfile(runProfile.id, {
        params: runParams, copies: runCopies,
      })
      runOpen = false
      notice = `Batch “${batch.name}” queued with ${batch.total} label${batch.total === 1 ? '' : 's'}.`
    } catch (err) {
      runError = message(err)
    } finally {
      running = false
    }
  }

  function cell(value: unknown) {
    if (value === null || value === undefined) return ''
    return String(value)
  }

  onMount(loadProfiles)
</script>

<div class="panel profiles-panel">
  <div class="spread profiles-head">
    <div>
      <h2>Print profiles</h2>
      <p class="small muted">Reusable data-to-label recipes. A profile picks a connector, query, template and printer; schedules and operators can reuse it without touching the query.</p>
    </div>
    {#if canManage}
      <Button onclick={openNew}>New profile</Button>
    {/if}
  </div>


  {#if loading}
    <p class="small muted" style="padding:16px">Loading profiles…</p>
  {:else if profiles.length === 0}
    <div class="empty-state" style="padding:28px 16px">
      <h3>No print profiles yet</h3>
      <p class="small muted">Create one for each recurring label: lots by SKU, shipments by customer, work orders, stock counts, or any SQL/file/HTTP dataset.</p>
    </div>
  {:else}
    <div class="table-wrap">
      <table class="data-table profiles-table">
        <thead>
          <tr><th>Status</th><th>Profile</th><th>Data source</th><th>Output</th><th>Target</th><th></th></tr>
        </thead>
        <tbody>
          {#each pagedProfiles as profile}
            <tr>
              <td><span class="status-pill {profile.enabled ? 'active' : 'paused'}">{profile.enabled ? 'active' : 'paused'}</span></td>
              <td>
                <strong>{profile.name}</strong>
                {#if profile.description}<div class="small muted profile-desc">{profile.description}</div>{/if}
                <div class="small muted">updated {formatDate(profile.updatedAt)}</div>
              </td>
              <td class="small">
                {profile.connectorName || profile.connectorId}
                <div class="small muted">{modeLabel(profile.mode)} · {profile.rowLimit} row limit</div>
              </td>
              <td class="small">
                {profile.templateName || profile.templateId}
                <div class="small muted">{profile.templateVersion ? `v${profile.templateVersion}` : 'latest published'}</div>
              </td>
              <td class="small">
                {profile.printerName || profile.printerId}
                <div class="small muted">{profile.copies} cop{profile.copies === 1 ? 'y' : 'ies'}</div>
              </td>
              <td>
                <div class="row profile-actions">
                  {#if canPrint}
                    <button class="btn primary" onclick={() => openRun(profile)} disabled={!profile.enabled}>Print now</button>
                  {/if}
                  {#if canManage}
                    <button class="btn" onclick={() => openEdit(profile)}>Edit</button>
                    <button class="btn" onclick={() => toggleProfile(profile)}>{profile.enabled ? 'Pause' : 'Enable'}</button>
                    <button class="btn danger" onclick={() => deleteProfile(profile)}>Delete</button>
                  {/if}
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
      <TablePager bind:page={profilePage} total={profiles.length} pageSize={profilePageSize} />
    </div>
  {/if}
</div>

{#if editorOpen}
  <div class="modal-backdrop" use:dismissable={() => (editorOpen = false)}>
    <form class="modal profile-modal" onsubmit={saveProfile}>
      <header class="modal-head">
        <div>
          <h2>{editing ? 'Edit print profile' : 'New print profile'}</h2>
          <p class="small muted" style="margin:4px 0 0">One profile = one data query + one template + one printer.</p>
        </div>
        <button type="button" class="modal-close icon-btn" onclick={() => (editorOpen = false)}>×</button>
      </header>
      <div class="modal-body">
        {#if formError}<div class="error-box" style="margin-bottom:12px">{formError}</div>{/if}
        {#if !connectors.length || !templates.length || !enabledPrinters.length}
          <div class="warn-box" role="status">
            A print profile needs one connector, one published template and one enabled printer before it can be saved.
            <ul>
              {#if !connectors.length}<li>Create a connector in <strong>Connectors</strong>.</li>{/if}
              {#if !templates.length}<li>Publish a template in <strong>Templates</strong>.</li>{/if}
              {#if !enabledPrinters.length}<li>Add or enable a printer in <strong>Print → Printers</strong>.</li>{/if}
            </ul>
          </div>
        {/if}

        <div class="grid-2">
          <label class="field"><span>Name</span><input class="input" bind:value={form.name} required placeholder="Lots by SKU" /></label>
          <label class="field"><span>Department folder</span>
            <select class="select" bind:value={form.folderId}>
              <option value="">Unassigned</option>
              {#each folders as folder}<option value={folder.id}>{folder.name}</option>{/each}
            </select>
          </label>
        </div>
        <label class="field"><span>Description (optional)</span><input class="input" bind:value={form.description} placeholder="One label per lot for a selected SKU" /></label>

        <div class="profile-section">
          <div class="spread">
            <strong>1 · Data source</strong>
            <span class="small muted">Connector, query and filters</span>
          </div>
          <label class="field">
            <span>Connector</span>
            <select class="select" value={form.connectorId} onchange={(e) => changeConnector(e.currentTarget.value)}>
              {#each connectors as connector}<option value={connector.id}>{connector.name} · {connector.kind.toUpperCase()}</option>{/each}
            </select>
          </label>
          <label class="field">
            <span>Query / JSON path</span>
            <textarea class="textarea mono" rows="5" bind:value={form.query} placeholder="SELECT ... WHERE sku = :sku"></textarea>
          </label>
          {#if formParamNames.length > 0}
            <div class="filter-grid">
              {#each formParamNames as name}
                <label class="field"><span class="mono">:{name}</span><input class="input" bind:value={form.params[name]} placeholder="Default filter value" /></label>
              {/each}
            </div>
          {/if}
          <div class="row" style="margin-top:8px">
            <button type="button" class="btn" onclick={previewQuery} disabled={previewing || !form.connectorId || !canPreview}>
              {previewing ? 'Previewing…' : 'Preview query'}
            </button>
            <span class="small muted">Uses the saved connector and current query override.</span>
          </div>
          {#if previewError}<div class="error-box" style="margin-top:10px">{previewError}</div>{/if}
          {#if preview}
            <div class="profile-preview">
              <div class="spread">
                <strong>{preview.rowCount} row{preview.rowCount === 1 ? '' : 's'}</strong>
                <span class="small muted">{preview.elapsedMs} ms · showing up to 5</span>
              </div>
              <div class="table-wrap">
                <table class="data-table">
                  <thead><tr>{#each preview.columns as column}<th>{column.name}</th>{/each}</tr></thead>
                  <tbody>
                    {#each preview.rows.slice(0, 5) as row}
                      <tr>{#each preview.columns as column}<td class="small">{cell(row[column.name])}</td>{/each}</tr>
                    {/each}
                  </tbody>
                </table>
              </div>
            </div>
          {/if}
        </div>

        <div class="profile-section">
          <div class="spread">
            <strong>2 · Data formats</strong>
            <span class="small muted">Optional transformations before template tokens</span>
          </div>
          {#if formatColumns().length === 0}
            <p class="small muted">Preview the query to load columns, or edit a profile with saved formats.</p>
          {:else}
            <div class="format-list">
              {#each formatColumns() as column}
                {@const spec = formatFor(column)}
                {@const type = spec.type || 'string'}
                <details class="format-item">
                  <summary>
                    <span class="mono">{column}</span>
                    <span class="small muted">{formatSummary(column)}</span>
                  </summary>
                  <div class="format-body">
                    <div class="format-head">
                      <label class="field"><span>Type</span>
                        <select class="select" value={type} onchange={(e) => setFormatType(column, e.currentTarget.value)}>
                          <option value="string">String</option>
                          <option value="number">Number</option>
                          <option value="date">Date / time</option>
                          <option value="boolean">Boolean</option>
                          <option value="concat">Concat fields</option>
                        </select>
                      </label>
                      <button type="button" class="btn" onclick={() => clearFormat(column)}>Clear format</button>
                    </div>

                    {#if type === 'string'}
                      <div class="grid-3">
                        <label class="field"><span>Case</span>
                          <select class="select" value={spec.case || ''} onchange={(e) => updateFormat(column, { case: e.currentTarget.value as FieldFormat['case'] })}>
                            <option value="">As-is</option><option value="upper">UPPER</option><option value="lower">lower</option><option value="title">Title Case</option>
                          </select>
                        </label>
                        <label class="field"><span>Max length</span><input class="input" type="number" min="0" max="4096" value={spec.maxLength ?? ''} oninput={(e) => updateFormat(column, { maxLength: numberOrUndefined(e.currentTarget.value) })} /></label>
                        <label class="checkbox"><input type="checkbox" checked={!!spec.trim} onchange={(e) => updateFormat(column, { trim: e.currentTarget.checked })} /> Trim spaces</label>
                      </div>
                      <div class="grid-2">
                        <label class="field"><span>Prefix</span><input class="input" value={spec.prefix || ''} oninput={(e) => updateFormat(column, { prefix: e.currentTarget.value })} /></label>
                        <label class="field"><span>Suffix</span><input class="input" value={spec.suffix || ''} oninput={(e) => updateFormat(column, { suffix: e.currentTarget.value })} /></label>
                      </div>
                      <div class="grid-2">
                        <label class="field"><span>Default for NULL/empty</span><input class="input" value={spec.default || ''} oninput={(e) => updateFormat(column, { default: e.currentTarget.value })} /></label>
                        <label class="field"><span>Regex replace pattern (RE2)</span><input class="input mono" value={spec.pattern || ''} placeholder="[^A-Za-z0-9-]" oninput={(e) => updateFormat(column, { pattern: e.currentTarget.value })} /></label>
                      </div>
                      <label class="field"><span>Replacement</span><input class="input mono" value={spec.replacement || ''} oninput={(e) => updateFormat(column, { replacement: e.currentTarget.value })} /></label>
                    {:else if type === 'number'}
                      <div class="grid-3">
                        <label class="field"><span>Decimals</span><input class="input" type="number" min="0" max="10" value={spec.decimals ?? ''} oninput={(e) => updateFormat(column, { decimals: numberOrUndefined(e.currentTarget.value) })} /></label>
                        <label class="field"><span>Decimal separator</span><input class="input" value={spec.decimalSeparator || ''} placeholder="." oninput={(e) => updateFormat(column, { decimalSeparator: e.currentTarget.value })} /></label>
                        <label class="checkbox"><input type="checkbox" checked={!!spec.thousands} onchange={(e) => updateFormat(column, { thousands: e.currentTarget.checked })} /> Thousands separator</label>
                      </div>
                      <div class="grid-2">
                        <label class="field"><span>Prefix</span><input class="input" value={spec.prefix || ''} oninput={(e) => updateFormat(column, { prefix: e.currentTarget.value })} /></label>
                        <label class="field"><span>Suffix</span><input class="input" value={spec.suffix || ''} oninput={(e) => updateFormat(column, { suffix: e.currentTarget.value })} /></label>
                      </div>
                    {:else if type === 'date'}
                      <div class="grid-3">
                        <label class="field"><span>Input format</span>
                          <select class="select" value={spec.dateInput || 'iso'} onchange={(e) => updateFormat(column, { dateInput: e.currentTarget.value })}>
                            <option value="iso">ISO / RFC3339</option><option value="date">YYYY-MM-DD</option><option value="datetime">YYYY-MM-DD HH:MM:SS</option><option value="unix">Unix seconds</option>
                          </select>
                        </label>
                        <label class="field"><span>Output layout</span><input class="input mono" value={spec.dateFormat || ''} placeholder="02/01/2006" oninput={(e) => updateFormat(column, { dateFormat: e.currentTarget.value })} /></label>
                        <label class="field"><span>Timezone</span><input class="input mono" value={spec.timezone || ''} placeholder="Asia/Ho_Chi_Minh" oninput={(e) => updateFormat(column, { timezone: e.currentTarget.value })} /></label>
                      </div>
                      <p class="small muted" style="margin:0">Output layout uses Go time layout, ví dụ <span class="mono">02/01/2006 15:04</span>.</p>
                    {:else if type === 'boolean'}
                      <div class="grid-2">
                        <label class="field"><span>True label</span><input class="input" value={spec.trueLabel || ''} placeholder="Yes" oninput={(e) => updateFormat(column, { trueLabel: e.currentTarget.value })} /></label>
                        <label class="field"><span>False label</span><input class="input" value={spec.falseLabel || ''} placeholder="No" oninput={(e) => updateFormat(column, { falseLabel: e.currentTarget.value })} /></label>
                      </div>
                    {:else if type === 'concat'}
                      <div class="grid-2">
                        <label class="field"><span>Fields (comma separated)</span><input class="input mono" value={(spec.fields || []).join(', ')} placeholder="lot, sku" oninput={(e) => setConcatFields(column, e.currentTarget.value)} /></label>
                        <label class="field"><span>Separator</span><input class="input mono" value={spec.separator || ''} placeholder="-" oninput={(e) => updateFormat(column, { separator: e.currentTarget.value })} /></label>
                      </div>
                    {/if}
                  </div>
                </details>
              {/each}
            </div>
          {/if}
        </div>

        <div class="profile-section">
          <div class="spread">
            <strong>3 · Label output</strong>
            <span class="small muted">Template, printer and row mode</span>
          </div>
          <div class="grid-2">
            <label class="field"><span>Template (published)</span>
              <select class="select" bind:value={form.templateId}>
                {#each templates as tpl}<option value={tpl.id}>{tpl.name} · v{tpl.latestVersion}</option>{/each}
              </select>
            </label>
            <label class="field"><span>Printer</span>
              <select class="select" bind:value={form.printerId}>
                {#each enabledPrinters as printer}<option value={printer.id}>{printer.name}{printer.agentId ? ' · Agent' : ' · Network'}</option>{/each}
              </select>
            </label>
          </div>
          <div class="grid-3">
            <label class="field"><span>Row mode</span>
              <select class="select" bind:value={form.mode}>
                <option value="per_row">One label per row</option>
                <option value="first_row">One label from first row</option>
              </select>
            </label>
            <label class="field"><span>Rows</span><input class="input" type="number" min="1" max="5000" bind:value={form.rowLimit} /></label>
            <label class="field"><span>Copies</span><input class="input" type="number" min="1" max="99" bind:value={form.copies} /></label>
          </div>
        </div>

        <label class="checkbox"><input type="checkbox" bind:checked={form.enabled} /> Enabled</label>
      </div>
      <footer class="modal-foot">
        <button type="button" class="btn" onclick={() => (editorOpen = false)}>Cancel</button>
        <button class="btn primary" type="submit" disabled={saving || !connectors.length || !templates.length || !enabledPrinters.length}>{saving ? 'Saving…' : 'Save profile'}</button>
      </footer>
    </form>
  </div>
{/if}

{#if runOpen && runProfile}
  <div class="modal-backdrop" use:dismissable={() => (runOpen = false)}>
    <form class="modal run-modal" onsubmit={runNow}>
      <header class="modal-head">
        <div>
          <h2>Print profile</h2>
          <p class="small muted" style="margin:4px 0 0">{runProfile.name} · {runProfile.connectorName} · {runProfile.printerName}</p>
        </div>
        <button type="button" class="modal-close icon-btn" onclick={() => (runOpen = false)}>×</button>
      </header>
      <div class="modal-body">
        {#if runError}<div class="error-box" style="margin-bottom:12px">{runError}</div>{/if}
        <div class="run-summary">
          <div><span class="small muted">Template</span><strong>{runProfile.templateName}</strong></div>
          <div><span class="small muted">Mode</span><strong>{modeLabel(runProfile.mode)}</strong></div>
          <div><span class="small muted">Row limit</span><strong>{runProfile.rowLimit}</strong></div>
          <div><span class="small muted">Printer</span><strong>{runProfile.printerName}</strong></div>
        </div>
        {#if runParamNames.length > 0}
          <div class="filter-grid" style="margin-top:12px">
            {#each runParamNames as name}
              <label class="field"><span class="mono">:{name}</span><input class="input" bind:value={runParams[name]} placeholder="Filter value" /></label>
            {/each}
          </div>
        {/if}
        <label class="field" style="margin-top:12px;max-width:160px"><span>Copies</span><input class="input" type="number" min="1" max="99" bind:value={runCopies} /></label>
        <p class="small muted" style="margin:8px 0 0">The server resolves the connector and creates a batch; jobs appear in Print → Batches and Queue.</p>
      </div>
      <footer class="modal-foot">
        <button type="button" class="btn" onclick={() => (runOpen = false)}>Cancel</button>
        <button class="btn primary" type="submit" disabled={running}>{running ? 'Queueing…' : 'Queue batch'}</button>
      </footer>
    </form>
  </div>
{/if}

<style>
  .profiles-panel { overflow: hidden; }
  .profiles-head { padding: 16px 18px; border-bottom: 1px solid var(--line); gap: 16px; align-items: flex-start; }
  .profiles-head h2 { margin: 0 0 4px; font-size: 16px; }
  .profiles-head p { margin: 0; max-width: 680px; }
  .profiles-table { width: 100%; border-collapse: collapse; table-layout: fixed; }
  .profiles-table th { text-align: left; padding: 10px 12px; border-bottom: 1px solid var(--line); background: #f8fafc; color: var(--muted); font-size: 10px; font-weight: 700; text-transform: uppercase; letter-spacing: .04em; }
  .profiles-table td { text-align: left; padding: 11px 12px; border-bottom: 1px solid #edf1f5; vertical-align: top; }
  .profiles-table tr:last-child td { border-bottom: 0; }
  .profiles-table th:nth-child(1) { width: 82px; }
  .profiles-table th:nth-child(2) { width: 22%; }
  .profiles-table th:nth-child(3) { width: 22%; }
  .profiles-table th:nth-child(4) { width: 20%; }
  .profiles-table th:nth-child(5) { width: 18%; }
  .profiles-table th:nth-child(6) { width: 260px; }
  .profile-desc { max-width: 320px; line-height: 1.35; margin-top: 2px; }
  .profile-actions { gap: 5px; flex-wrap: wrap; }
  .profile-actions .btn { padding: 5px 8px; font-size: 11px; }
  .profile-modal { width: min(960px, calc(100vw - 32px)); }
  .format-list {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .format-item {
    border: 1px solid #e0e0e0;
    background: #fff;
  }
  .format-item summary {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    padding: 0.5rem 0.75rem;
    cursor: pointer;
  }
  .format-body {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding: 0.75rem;
    border-top: 1px solid #e0e0e0;
    background: #f4f4f4;
  }
  .format-head {
    display: flex;
    align-items: flex-end;
    gap: 0.75rem;
  }
  .format-head .field { flex: 1; }
  .run-modal { width: min(560px, calc(100vw - 32px)); }
  .profile-section { margin: 14px 0; padding: 12px 14px; border: 1px solid var(--line); border-radius: 10px; background: #fbfcfd; }
  .profile-section > .spread { margin-bottom: 10px; }
  .filter-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 8px; }
  .profile-preview { margin-top: 10px; border: 1px solid var(--line); border-radius: 8px; overflow: hidden; background: #fff; }
  .profile-preview > .spread { padding: 8px 10px; border-bottom: 1px solid var(--line); }
  .profile-preview .data-table th, .profile-preview .data-table td { text-align: left; padding: 6px 9px; border-bottom: 1px solid #edf1f5; white-space: nowrap; max-width: 240px; overflow: hidden; text-overflow: ellipsis; }
  .profile-preview .data-table tr:last-child td { border-bottom: 0; }
  .run-summary { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; padding: 12px; border: 1px solid var(--line); border-radius: 9px; background: #f8fafc; }
  .run-summary div { display: flex; flex-direction: column; gap: 3px; min-width: 0; }
  .run-summary strong { font-size: 12.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .grid-3 { display: grid; grid-template-columns: 1.4fr .8fr .8fr; gap: 10px; }
  @media (max-width: 900px) {
    .profiles-table { min-width: 980px; }
    .profiles-head { flex-direction: column; }
    .grid-3 { grid-template-columns: 1fr; }
  }
</style>
