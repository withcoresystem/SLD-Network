<script lang="ts">
  import { onMount } from 'svelte'
  import { api } from '../lib/api'
  import type { Branding, Me, TemplateSummary } from '../lib/types'
  import { ClickableTile, InlineLoading, PageHeader, Tag, Tile } from 'carbon-components-svelte'

  let { branding, me, onnavigate }: { branding: Branding; me: Me; onnavigate: (path: string) => void } = $props()
  let recent = $state<TemplateSummary[]>([])
  let loadingRecent = $state(true)

  const can = (permission: string) => me.permissions.includes(permission)

  onMount(async () => {
    try {
      recent = (await api.recentTemplates(6)).items
    } catch {
      recent = []
    } finally {
      loadingRecent = false
    }
  })

  function openTemplate(id: string) {
    window.open(`/designer/${encodeURIComponent(id)}`, '_blank', 'noopener')
  }

  function tagType(status: string) {
    if (status === 'published') return 'green'
    if (status === 'archived') return 'gray'
    return 'warm-gray'
  }
</script>

<PageHeader
  title={`Good to see you, ${me.user.displayName || me.user.username}.`}
  subtitle={`Central label operations for ${branding.displayName}.`}
>
  <svelte:fragment slot="actions">
    <Tag type="green">Server ready</Tag>
  </svelte:fragment>
</PageHeader>

<div class="page-body">
  <div class="metric-grid">
    <Tile>
      <div class="metric-tile">
        <span class="metric-label">Your roles</span>
        <strong class="metric-value">{me.roles.length}</strong>
        <div class="tag-row">
          {#each me.roles as role}<Tag type="blue" size="sm">{role.name}</Tag>{/each}
        </div>
      </div>
    </Tile>
    <Tile>
      <div class="metric-tile">
        <span class="metric-label">Permissions</span>
        <strong class="metric-value">{me.permissions.length}</strong>
        <span class="metric-note">Server-enforced access for this account.</span>
      </div>
    </Tile>
    <Tile>
      <div class="metric-tile">
        <span class="metric-label">Recent templates</span>
        <strong class="metric-value">{loadingRecent ? '…' : recent.length}</strong>
        <span class="metric-note">Opened by you recently.</span>
      </div>
    </Tile>
  </div>

  <div class="dashboard-grid">
    <section>
      <h2 class="section-title">Quick actions</h2>
      <p class="section-subtitle">Start the work that matters most.</p>
      <div class="quick-grid">
        {#if can('template.read')}
          <ClickableTile href="/templates" on:click={(e) => { e.preventDefault(); onnavigate('/templates') }}>
            <strong>Manage templates</strong>
            <p>Search, organize and publish label templates.</p>
          </ClickableTile>
        {/if}
        {#if can('job.read')}
          <ClickableTile href="/print" on:click={(e) => { e.preventDefault(); onnavigate('/print') }}>
            <strong>Print queue</strong>
            <p>Submit jobs and watch printers in real time.</p>
          </ClickableTile>
        {/if}
        {#if can('connector.read')}
          <ClickableTile href="/connectors" on:click={(e) => { e.preventDefault(); onnavigate('/connectors') }}>
            <strong>Data connectors</strong>
            <p>Read-only SQL preview and batch data wizard.</p>
          </ClickableTile>
        {/if}
        {#if can('notification.read')}
          <ClickableTile href="/notifications" on:click={(e) => { e.preventDefault(); onnavigate('/notifications') }}>
            <strong>Notifications</strong>
            <p>SMTP email or webhook alerts for connector health.</p>
          </ClickableTile>
        {/if}
        {#if can('branding.manage')}
          <ClickableTile href="/branding" on:click={(e) => { e.preventDefault(); onnavigate('/branding') }}>
            <strong>Branding</strong>
            <p>Upload logo/favicon and set the web identity.</p>
          </ClickableTile>
        {/if}
        {#if can('user.read')}
          <ClickableTile href="/users" on:click={(e) => { e.preventDefault(); onnavigate('/users') }}>
            <strong>Users & roles</strong>
            <p>Create accounts and combine roles for small IT teams.</p>
          </ClickableTile>
        {/if}
      </div>
    </section>

    <section>
      <h2 class="section-title">Recent templates</h2>
      <p class="section-subtitle">Pick up where you left off.</p>
      {#if loadingRecent}
        <InlineLoading description="Loading recent templates" />
      {:else if recent.length === 0}
        <Tile>
          <strong>No recent templates yet</strong>
          <p>Open a template from the Template manager to see it here.</p>
        </Tile>
      {:else}
        <div class="recent-list">
          {#each recent as tpl}
            <ClickableTile
              href={`/designer/${encodeURIComponent(tpl.id)}`}
              target="_blank"
              rel="noopener"
              on:click={(e) => { e.preventDefault(); openTemplate(tpl.id) }}
            >
              <div class="recent-row">
                <div>
                  <strong>{tpl.name}</strong>
                  <span>v{tpl.latestVersion || 'draft'} · {tpl.status}</span>
                </div>
                <Tag type={tagType(tpl.status)} size="sm">{tpl.status}</Tag>
              </div>
            </ClickableTile>
          {/each}
        </div>
      {/if}
    </section>
  </div>
</div>

<style>
  .page-body {
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
  }
  .metric-grid {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 1rem;
  }
  .metric-tile {
    min-height: 8.5rem;
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }
  .metric-label {
    color: var(--cds-text-secondary, #525252);
    font-size: 0.75rem;
  }
  .metric-value {
    font-size: 2rem;
    font-weight: 400;
    line-height: 1.1;
  }
  .metric-note {
    color: var(--cds-text-helper, #6f6f6f);
    font-size: 0.75rem;
  }
  .tag-row {
    display: flex;
    gap: 0.25rem;
    flex-wrap: wrap;
    margin-top: 0.25rem;
  }
  .dashboard-grid {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 1rem;
    align-items: start;
  }
  .dashboard-grid > section:first-child { grid-column: span 2; }
  .dashboard-grid > section:last-child { grid-column: span 1; }
  .section-title {
    margin: 0 0 0.25rem;
    font-size: 1rem;
    font-weight: 600;
  }
  .section-subtitle {
    margin: 0 0 0.75rem;
    color: var(--cds-text-secondary, #525252);
    font-size: 0.875rem;
  }
  .quick-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 1rem;
  }
  .quick-grid :global(.bx--tile) {
    min-height: 7rem;
  }
  .quick-grid strong {
    display: block;
    margin-bottom: 0.25rem;
  }
  .quick-grid p {
    margin: 0;
    color: var(--cds-text-secondary, #525252);
    font-size: 0.875rem;
  }
  .recent-list {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .recent-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
  }
  .recent-row span {
    display: block;
    color: var(--cds-text-secondary, #525252);
    font-size: 0.75rem;
  }
  :global(.recent-list .bx--tile) {
    padding: 0.875rem 1rem;
  }
  @media (max-width: 66rem) {
    .metric-grid { grid-template-columns: 1fr; }
    .dashboard-grid { grid-template-columns: 1fr; }
    .dashboard-grid > section { grid-column: auto; }
  }
  @media (max-width: 42rem) {
    .quick-grid { grid-template-columns: 1fr; }
  }
</style>
