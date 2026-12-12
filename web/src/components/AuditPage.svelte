<script lang="ts">
  import { onMount } from 'svelte'
  import {
    Button,
    Column,
    DataTable,
    Grid,
    InlineLoading,
    Modal,
    PageHeader,
    Pagination,
    Row,
    Select,
    SelectItem,
    Tag,
    TextInput,
    Tile,
  } from 'carbon-components-svelte'
  import { api, ApiError } from '../lib/api'
  import type { AuditEvent } from '../lib/types'
  import { pushToast } from '../lib/toast'

  let { permissions }: { permissions: string[] } = $props()
  const canExport = $derived(permissions.includes('audit.export'))

  let items = $state<AuditEvent[]>([])
  let total = $state(0)
  let loading = $state(true)
  let error = $state('')
  $effect(() => { if (error) pushToast('error', 'Audit error', error) })

  let selected = $state<AuditEvent | null>(null)
  let detailOpen = $state(false)
  let searchTimer: ReturnType<typeof setTimeout> | undefined

  let q = $state('')
  let action = $state('')
  let outcome = $state('')
  let severity = $state('')
  let fromDate = $state('')
  let toDate = $state('')
  let limit = $state(50)
  let offset = $state(0)

  const headers = [
    { key: 'time' as const, value: 'Time', sort: false as const },
    { key: 'actor' as const, value: 'Actor', sort: false as const },
    { key: 'action' as const, value: 'Action', sort: false as const },
    { key: 'resource' as const, value: 'Resource', sort: false as const },
    { key: 'result' as const, value: 'Outcome', sort: false as const },
  ]

  const rows = $derived(items.map((item) => ({
    id: item.eventId,
    time: formatTime(item.occurredAt),
    seq: item.eventSeq,
    actor: item.actorName || item.actorId || item.actorType,
    actorType: item.actorType,
    action: item.action,
    resource: item.resourceType,
    resourceId: item.resourceId || '',
    result: item.outcome,
    severity: item.severity,
    source: item.sourceIp || '—',
  })))

  const page = $derived(Math.floor(offset / limit) + 1)

  function message(err: unknown) {
    return err instanceof ApiError ? err.message : err instanceof Error ? err.message : String(err)
  }

  function params() {
    return {
      q: q.trim() || undefined,
      action: action.trim() || undefined,
      outcome: outcome || undefined,
      severity: severity || undefined,
      from: fromDate ? new Date(`${fromDate}T00:00:00`).toISOString() : undefined,
      to: toDate ? new Date(`${toDate}T23:59:59.999`).toISOString() : undefined,
    }
  }

  async function load() {
    loading = true
    error = ''
    try {
      const res = await api.listAudit({ ...params(), limit, offset })
      items = res.items
      total = res.total
    } catch (err) {
      error = message(err)
      items = []
      total = 0
    } finally {
      loading = false
    }
  }

  function applyFilters() {
    offset = 0
    load()
  }

  function resetFilters() {
    q = ''
    action = ''
    outcome = ''
    severity = ''
    fromDate = ''
    toDate = ''
    offset = 0
    load()
  }

  function onSearch() {
    if (searchTimer) clearTimeout(searchTimer)
    searchTimer = setTimeout(applyFilters, 250)
  }

  function onPageChange(event: CustomEvent<{ page?: number; pageSize?: number }>) {
    if (!event.detail.page) return
    offset = (event.detail.page - 1) * limit
    load()
  }

  function exportAudit() {
    window.location.assign(api.auditExportURL(params()))
  }

  function formatTime(value: string) {
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
  }

  function metadata(item: AuditEvent) {
    if (!item.metadata || Object.keys(item.metadata).length === 0) return '—'
    return JSON.stringify(item.metadata, null, 2)
  }

  function openDetail(event: CustomEvent<{ row: { id: string } }>) {
    const item = items.find((candidate) => candidate.eventId === event.detail.row.id)
    if (!item) return
    selected = item
    detailOpen = true
  }

  function outcomeClass(value: string) {
    if (value === 'success') return 'success'
    if (value === 'failure') return 'failed'
    if (value === 'denied') return 'denied'
    return 'warm-gray'
  }

  onMount(load)
</script>

<PageHeader title="Audit" subtitle="Append-only audit trail with hash chain. Search actions, resources, actors and outcomes.">
  <svelte:fragment slot="actions">
    <Tag type="gray">{total} events</Tag>
    <Button kind="tertiary" onclick={load} disabled={loading}>{loading ? 'Loading…' : 'Refresh'}</Button>
    {#if canExport}<Button onclick={exportAudit}>Export JSONL</Button>{/if}
  </svelte:fragment>
</PageHeader>

<Tile>
  <div class="audit-filters">
    <TextInput labelText="Search" size="sm" bind:value={q} on:input={onSearch} placeholder="Action, resource, actor, request ID…" />
    <TextInput labelText="Action prefix" size="sm" bind:value={action} on:change={applyFilters} placeholder="template." />
    <Select labelText="Outcome" size="sm" bind:selected={outcome} on:change={applyFilters}>
      <SelectItem value="" text="All outcomes" />
      <SelectItem value="success" text="Success" />
      <SelectItem value="failure" text="Failure" />
      <SelectItem value="denied" text="Denied" />
    </Select>
    <Select labelText="Severity" size="sm" bind:selected={severity} on:change={applyFilters}>
      <SelectItem value="" text="All severities" />
      <SelectItem value="info" text="Info" />
      <SelectItem value="warning" text="Warning" />
      <SelectItem value="error" text="Error" />
      <SelectItem value="critical" text="Critical" />
    </Select>
    <TextInput labelText="From" size="sm" type="date" bind:value={fromDate} on:change={applyFilters} />
    <TextInput labelText="To" size="sm" type="date" bind:value={toDate} on:change={applyFilters} />
    <div class="filter-actions">
      <Button size="sm" kind="ghost" onclick={resetFilters}>Reset</Button>
      <Button size="sm" onclick={applyFilters}>Apply</Button>
    </div>
  </div>
</Tile>

{#if loading}
  <InlineLoading description="Loading audit events" />
{:else if items.length === 0}
  <Tile>No audit events match these filters.</Tile>
{:else}
  <Grid class="page-grid">
    <Row>
      <Column sm={4} md={8} lg={16}>
        <div class="audit-table-wrap">
        <DataTable {headers} {rows} size="short" on:click:row={openDetail}>
          <svelte:fragment slot="cell" let:cell let:row>
            {#if cell.key === 'time'}
              <div class="cell-stack"><strong>{cell.value}</strong><span>seq {row.seq}</span></div>
            {:else if cell.key === 'actor'}
              <div class="cell-stack"><strong>{cell.value}</strong><span>{row.actorType}</span></div>
            {:else if cell.key === 'action'}
              <span class="mono">{cell.value}</span>
            {:else if cell.key === 'resource'}
              <div class="cell-stack"><span>{cell.value}</span>{#if row.resourceId}<span class="mono">{row.resourceId}</span>{/if}</div>
            {:else if cell.key === 'result'}
              <div class="cell-stack audit-outcome"><span class="badge {outcomeClass(row.result)}">{row.result}</span><span>{row.severity}</span></div>
            {:else}
              {cell.value}
            {/if}
          </svelte:fragment>
        </DataTable>
        </div>
        <div class="pager">
          <Pagination
            page={page}
            pageSize={limit}
            totalItems={total}
            pageSizeInputDisabled
            on:change={onPageChange}
          />
        </div>
      </Column>
    </Row>
  </Grid>
{/if}

<Modal
  bind:open={detailOpen}
  passiveModal
  size="lg"
  modalHeading={selected?.action ?? 'Audit event'}
  modalLabel={selected ? `${selected.resourceType} · ${selected.outcome}` : undefined}
>
  {#if selected}
    <dl class="detail-grid">
      <dt>Time</dt><dd>{formatTime(selected.occurredAt)}</dd>
      <dt>Event ID</dt><dd class="mono">{selected.eventId}</dd>
      <dt>Sequence</dt><dd>{selected.eventSeq}</dd>
      <dt>Actor</dt><dd>{selected.actorName || selected.actorId || selected.actorType}</dd>
      <dt>Action</dt><dd class="mono">{selected.action}</dd>
      <dt>Resource</dt><dd>{selected.resourceType}{selected.resourceId ? ` · ${selected.resourceId}` : ''}</dd>
      <dt>Outcome</dt><dd>{selected.outcome} · {selected.severity}</dd>
      <dt>Source</dt><dd class="mono">{selected.sourceIp || '—'}</dd>
    </dl>
    <h3 class="detail-title">Metadata</h3>
    <pre class="metadata">{metadata(selected)}</pre>
  {/if}
</Modal>

<style>
  .audit-filters {
    display: flex;
    flex-wrap: wrap;
    gap: 1rem;
    align-items: flex-end;
  }
  .audit-filters :global(.bx--form-item) {
    flex: 1 1 8.5rem;
    min-width: 8.5rem;
  }
  .audit-filters :global(.bx--form-item:first-child) {
    flex-basis: 14rem;
  }
  .filter-actions {
    display: flex;
    gap: 0.5rem;
    margin-inline-start: auto;
  }
  .audit-table-wrap {
    width: 100%;
    max-width: 100%;
    min-width: 0;
    overflow-x: auto;
    overflow-y: hidden;
    -webkit-overflow-scrolling: touch;
    scrollbar-gutter: stable;
  }
  .audit-table-wrap :global(.bx--data-table) {
    width: 100%;
    min-width: 0;
    table-layout: auto;
  }
  .audit-table-wrap :global(.bx--data-table th),
  .audit-table-wrap :global(.bx--data-table td) {
    white-space: normal;
    overflow-wrap: anywhere;
    word-break: break-word;
  }
  /* Outcome only needs its content width; let Resource/Action use the rest. */
  .audit-table-wrap :global(.bx--data-table th:nth-child(5)),
  .audit-table-wrap :global(.bx--data-table td:nth-child(5)) {
    width: 1%;
    white-space: nowrap;
  }
  .audit-table-wrap :global(.bx--data-table th:last-child),
  .audit-table-wrap :global(.bx--data-table td:last-child) {
    padding-right: 0.75rem;
  }
  .cell-stack {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 0.125rem;
  }
  .audit-outcome :global(.badge) {
    flex: 0 0 auto;
    max-width: 100%;
  }
  .cell-stack span:not(.badge) {
    color: var(--cds-text-secondary, #525252);
    font-size: 0.75rem;
  }
  .mono {
    font-family: var(--cds-code-01-font-family, "IBM Plex Mono", monospace);
  }
  .pager {
    margin-top: 1rem;
  }
  .detail-grid {
    display: grid;
    grid-template-columns: 9rem 1fr;
    gap: 0.5rem 1rem;
    margin: 0 0 1.5rem;
    font-size: 0.875rem;
  }
  .detail-grid dt {
    color: var(--cds-text-secondary, #525252);
  }
  .detail-grid dd {
    margin: 0;
    word-break: break-word;
  }
  .detail-title {
    margin-bottom: 0.5rem;
  }
  .metadata {
    margin: 0;
    padding: 1rem;
    background: #f4f4f4;
    font-family: var(--cds-code-01-font-family, "IBM Plex Mono", monospace);
    font-size: 0.75rem;
    overflow: auto;
    max-height: 16rem;
  }
  @media (max-width: 42rem) {
    .audit-filters { flex-direction: column; align-items: stretch; }
    .filter-actions { margin-inline-start: 0; }
  }
  @media (max-width: 48rem) {
    .audit-table-wrap :global(.bx--data-table th),
    .audit-table-wrap :global(.bx--data-table td) {
      padding-left: 0.5rem;
      padding-right: 0.5rem;
    }
    .audit-table-wrap :global(.bx--data-table th:last-child),
    .audit-table-wrap :global(.bx--data-table td:last-child) {
      padding-right: 0.75rem;
    }
  }
</style>
