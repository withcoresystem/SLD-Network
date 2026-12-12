<script lang="ts">
  import { onMount } from 'svelte'
  import { api, ApiError } from '../lib/api'
  import Icon from './Icon.svelte'
  import { Button, DataTable, PageHeader, Tag } from 'carbon-components-svelte'
  import { dismissable } from '../lib/dismissable'
  import TablePager from './TablePager.svelte'
  import type { NotificationOutboxItem, NotificationProfile, NotificationSettings } from '../lib/types'
  import { pushToast } from '../lib/toast'

  let { permissions }: { permissions: string[] } = $props()
  const canManage = $derived(permissions.includes('notification.manage'))
  const canTest = $derived(permissions.includes('notification.test'))

  const emptyForm = () => ({
    enabled: false, provider: 'smtp', fromAddress: '', recipients: '', webhookUrl: '',
    notifyHealthFailed: true, notifyDrift: true, notifyRecovered: true,
    smtpHost: '', smtpPort: 587, smtpUsername: '', smtpAuth: 'password', smtpTls: 'starttls',
    smtpPassword: '', clearSmtpPassword: false,
    oauthProvider: 'microsoft', oauthClientId: '', oauthTenant: '',
    oauthTokenUrl: '', oauthScope: '',
    oauthClientSecret: '', clearOAuthClientSecret: false,
    oauthRefreshToken: '', clearOAuthRefreshToken: false,
    webhookAuth: 'none', webhookUsername: '', webhookSecret: '', clearWebhookSecret: false,
    webhookApiKeyHeader: 'X-API-Key', webhookHmacSecret: '', clearWebhookHmacSecret: false,
    webhookHmacHeader: 'X-SLD-Signature',
  })

  const NOTIFICATION_EVENTS = [
    { id: 'connector.health_failed', label: 'Connector health failed' },
    { id: 'connector.drift', label: 'Schema drift detected' },
    { id: 'connector.health_recovered', label: 'Connector recovered' },
    { id: 'printer.job_failed', label: 'Print job failed' },
    { id: 'printer.offline', label: 'Printer offline' },
    { id: 'printer.recovered', label: 'Printer recovered' },
    { id: 'agent.offline', label: 'Agent offline' },
  ]

  let settings = $state<NotificationSettings | null>(null)
  let outbox = $state<NotificationOutboxItem[]>([])
  const outboxHeaders = [
    { key: 'status' as const, value: 'Status', sort: false as const },
    { key: 'event' as const, value: 'Event', sort: false as const },
    { key: 'subject' as const, value: 'Subject', sort: false as const },
    { key: 'attempts' as const, value: 'Attempts' },
    { key: 'created' as const, value: 'Created' },
    { key: 'action' as const, value: '', sort: false as const },
  ]
  let outboxPage = $state(1)
  const outboxPageSize = 50
  const allOutboxRows = $derived(outbox.map((item) => ({
    id: item.id,
    status: item.status,
    event: item.event,
    provider: item.provider,
    subject: item.subject,
    lastError: item.lastError || '',
    attempts: item.attempts,
    created: formatDate(item.createdAt),
    enabled: form.enabled,
    raw: item,
  })))
  const outboxRows = $derived(allOutboxRows.slice((outboxPage - 1) * outboxPageSize, outboxPage * outboxPageSize))
  function outboxStatusType(value: string) {
    if (value === 'sent') return 'green'
    if (value === 'failed') return 'red'
    return 'gray'
  }
  let profiles = $state<NotificationProfile[]>([])
  let profileOpen = $state(false)
  let profileEditing = $state<NotificationProfile | null>(null)
  let profileSaving = $state(false)
  let profileTesting = $state(false)
  let profileError = $state('')
  let profileForm = $state({
    name: '', enabled: true, recipients: '',
    events: ['connector.health_failed', 'connector.drift', 'connector.health_recovered', 'printer.job_failed', 'printer.offline', 'printer.recovered', 'agent.offline'] as string[],
    subjectTemplate: '', bodyTemplate: '',
  })
  let form = $state(emptyForm())
  let loading = $state(true)
  let saving = $state(false)
  let testing = $state(false)
  let error = $state('')
  let notice = $state('')
  $effect(() => { if (error) pushToast('error', 'Notification error', error) })
  $effect(() => { if (notice) pushToast('success', 'Notification', notice) })


  function message(err: unknown) {
    return err instanceof ApiError ? err.message : err instanceof Error ? err.message : String(err)
  }

  function formatDate(value?: string) {
    if (!value) return '—'
    const date = new Date(value)
    if (Number.isNaN(date.getTime())) return value
    if (date.getFullYear() < 2000) return 'Never'
    return date.toLocaleString()
  }

  function applySettings(value: NotificationSettings) {
    settings = value
    form = {
      enabled: value.enabled, provider: value.provider, fromAddress: value.fromAddress,
      recipients: value.recipients, webhookUrl: value.webhookUrl,
      notifyHealthFailed: value.notifyHealthFailed, notifyDrift: value.notifyDrift,
      notifyRecovered: value.notifyRecovered,
      smtpHost: value.smtpHost || '', smtpPort: value.smtpPort || 587,
      smtpUsername: value.smtpUsername || '', smtpAuth: value.smtpAuth || 'password',
      smtpTls: value.smtpTls || 'starttls', smtpPassword: '', clearSmtpPassword: false,
      oauthProvider: value.oauthProvider || 'microsoft', oauthClientId: value.oauthClientId || '',
      oauthTenant: value.oauthTenant || '', oauthTokenUrl: value.oauthTokenUrl || '',
      oauthScope: value.oauthScope || '', oauthClientSecret: '', clearOAuthClientSecret: false,
      oauthRefreshToken: '', clearOAuthRefreshToken: false,
      webhookAuth: value.webhookAuth || 'none', webhookUsername: value.webhookUsername || '',
      webhookSecret: '', clearWebhookSecret: false,
      webhookApiKeyHeader: value.webhookApiKeyHeader || 'X-API-Key',
      webhookHmacSecret: '', clearWebhookHmacSecret: false,
      webhookHmacHeader: value.webhookHmacHeader || 'X-SLD-Signature',
    }
  }

  async function load() {
    loading = true
    error = ''
    try {
      const [value, list, profileList] = await Promise.all([
        api.getNotificationSettings(),
        api.listNotifications(100),
        api.listNotificationProfiles(),
      ])
      applySettings(value)
      outbox = list.items
      profiles = profileList.items
    } catch (err) {
      error = message(err)
    } finally {
      loading = false
    }
  }

  async function saveSettings(): Promise<boolean> {
    saving = true
    error = ''
    notice = ''
    try {
      const value = await api.updateNotificationSettings({ ...form })
      applySettings(value)
      notice = 'Notification settings saved.'
      return true
    } catch (err) {
      error = message(err)
      return false
    } finally {
      saving = false
    }
  }

  async function testNotification() {
    testing = true
    error = ''
    notice = ''
    try {
      if (!(await saveSettings())) return
      await api.testNotification()
      notice = 'Test notification sent.'
    } catch (err) {
      error = message(err)
    } finally {
      testing = false
    }
  }

  function openNewProfile() {
    profileEditing = null
    profileError = ''
    profileForm = {
      name: '', enabled: true, recipients: '',
      events: ['connector.health_failed', 'connector.drift', 'connector.health_recovered', 'printer.job_failed', 'printer.offline', 'printer.recovered', 'agent.offline'],
      subjectTemplate: '', bodyTemplate: '',
    }
    profileOpen = true
  }

  function openEditProfile(profile: NotificationProfile) {
    profileEditing = profile
    profileError = ''
    profileForm = {
      name: profile.name, enabled: profile.enabled, recipients: profile.recipients,
      events: [...profile.events], subjectTemplate: profile.subjectTemplate, bodyTemplate: profile.bodyTemplate,
    }
    profileOpen = true
  }

  function toggleProfileEvent(id: string) {
    profileForm.events = profileForm.events.includes(id)
      ? profileForm.events.filter((event) => event !== id)
      : [...profileForm.events, id]
  }

  async function saveProfile(event: SubmitEvent) {
    event.preventDefault()
    profileSaving = true
    profileError = ''
    try {
      if (profileEditing) await api.updateNotificationProfile(profileEditing.id, profileForm)
      else await api.createNotificationProfile(profileForm)
      profiles = (await api.listNotificationProfiles()).items
      profileOpen = false
      profileEditing = null
      notice = 'Notification profile saved.'
    } catch (err) {
      profileError = message(err)
    } finally {
      profileSaving = false
    }
  }

  async function deleteProfile(profile: NotificationProfile) {
    if (!window.confirm(`Delete notification profile “${profile.name}”?`)) return
    try {
      await api.deleteNotificationProfile(profile.id)
      profiles = profiles.filter((item) => item.id !== profile.id)
    } catch (err) {
      error = message(err)
    }
  }

  async function testProfile(profile: NotificationProfile) {
    profileTesting = true
    profileError = ''
    try {
      await api.testNotificationProfile(profile.id)
      notice = `Test message queued for profile “${profile.name}”.`
      outbox = (await api.listNotifications(100)).items
    } catch (err) {
      profileError = message(err)
    } finally {
      profileTesting = false
    }
  }

  async function retryNotification(item: NotificationOutboxItem) {
    try {
      await api.retryNotification(item.id)
      notice = `Notification retry queued for “${item.event}”.`
      outbox = (await api.listNotifications(100)).items
    } catch (err) {
      error = message(err)
    }
  }

  async function refreshOutbox() {
    try {
      outbox = (await api.listNotifications(100)).items
    } catch (err) {
      error = message(err)
    }
  }

  onMount(load)
</script>

<PageHeader title="Notifications" subtitle="One delivery channel, then routing profiles decide which events reach which team.">
  <svelte:fragment slot="actions">
    <Tag type={form.enabled ? 'green' : 'gray'}>{form.enabled ? 'Enabled' : 'Disabled'}</Tag>
    <Button kind="tertiary" onclick={refreshOutbox}>Refresh outbox</Button>
  </svelte:fragment>
</PageHeader>


{#if loading}
  <div class="empty">Loading notification settings…</div>
{:else}
  <div class="notification-layout">
    <section class="panel panel-pad delivery-panel">
      <h2 style="margin-top:0">Delivery channel</h2>
      <p class="small muted" style="margin:4px 0 10px">SMTP and webhook are transports. Routing profiles below choose recipients, events and message content.</p>
      <label class="checkbox"><input type="checkbox" bind:checked={form.enabled} /> Enable notifications</label>

      <div class="grid-2" style="margin-top:14px">
        <label class="field"><span>Transport</span>
          <select class="select" bind:value={form.provider}>
            <option value="smtp">SMTP email</option>
            <option value="webhook">HTTPS webhook</option>
          </select>
        </label>
        {#if form.provider === 'smtp'}
          <label class="field"><span>Fallback recipients</span><input class="input" bind:value={form.recipients} placeholder="ops@example.com, it@example.com" /></label>
        {/if}
      </div>
      {#if form.provider === 'webhook'}
        <div class="notice-box" style="margin-bottom:10px">Webhook profiles do not use email recipients. Each matching event is POSTed to the webhook URL with <span class="mono">event</span>, <span class="mono">subject</span>, <span class="mono">body</span> and <span class="mono">occurredAt</span>.</div>
      {/if}

      {#if form.provider === 'smtp'}
        <label class="field"><span>From address</span><input class="input" bind:value={form.fromAddress} placeholder="SLD-Network <alerts@example.com>" /></label>
        <div class="smtp-grid">
          <label class="field"><span>SMTP host</span><input class="input" bind:value={form.smtpHost} placeholder="smtp.office365.com" /></label>
          <label class="field"><span>Port</span><input class="input" type="number" bind:value={form.smtpPort} /></label>
        </div>
        <div class="grid-2">
          <label class="field"><span>Username</span><input class="input" bind:value={form.smtpUsername} placeholder="alerts@example.com" /></label>
          <label class="field"><span>TLS</span>
            <select class="select" bind:value={form.smtpTls}>
              <option value="starttls">STARTTLS (587)</option>
              <option value="tls">Implicit TLS (465)</option>
              <option value="none">None (relay only)</option>
            </select>
          </label>
        </div>
        <label class="field"><span>Authentication</span>
          <select class="select" bind:value={form.smtpAuth}>
            <option value="password">Password / app password</option>
            <option value="oauth2">OAuth2 / XOAUTH2</option>
          </select>
        </label>

        {#if form.smtpAuth === 'password'}
          <label class="field"><span>SMTP password / app password</span>
            <input class="input" type="password" bind:value={form.smtpPassword}
              placeholder={settings?.hasSmtpPassword ? 'saved password present — leave blank to keep' : ''} />
          </label>
          {#if settings?.hasSmtpPassword}
            <label class="checkbox"><input type="checkbox" bind:checked={form.clearSmtpPassword} /> Remove saved SMTP password</label>
          {/if}
        {:else}
          <div class="grid-2">
            <label class="field"><span>OAuth2 provider</span>
              <select class="select" bind:value={form.oauthProvider}>
                <option value="microsoft">Microsoft 365 / Outlook</option>
                <option value="google">Google Workspace / Gmail</option>
                <option value="custom">Custom OAuth2</option>
              </select>
            </label>
            <label class="field"><span>Client ID</span><input class="input" bind:value={form.oauthClientId} /></label>
          </div>
          {#if form.oauthProvider === 'microsoft'}
            <label class="field"><span>Tenant ID / domain</span><input class="input" bind:value={form.oauthTenant} placeholder="common or contoso.onmicrosoft.com" /></label>
          {/if}
          {#if form.oauthProvider === 'custom'}
            <div class="grid-2">
              <label class="field"><span>Token URL</span><input class="input mono" bind:value={form.oauthTokenUrl} placeholder="https://idp.example.com/oauth2/token" /></label>
              <label class="field"><span>Scope</span><input class="input" bind:value={form.oauthScope} placeholder="mail.send offline_access" /></label>
            </div>
          {/if}
          <div class="grid-2">
            <label class="field"><span>Client secret</span><input class="input" type="password" bind:value={form.oauthClientSecret}
              placeholder={settings?.hasOAuthClientSecret ? 'saved secret present — leave blank to keep' : ''} /></label>
            <label class="field"><span>Refresh token</span><input class="input" type="password" bind:value={form.oauthRefreshToken}
              placeholder={settings?.hasOAuthRefreshToken ? 'saved refresh token present — leave blank to keep' : ''} /></label>
          </div>
          {#if settings?.hasOAuthClientSecret}
            <label class="checkbox"><input type="checkbox" bind:checked={form.clearOAuthClientSecret} /> Remove saved client secret</label>
          {/if}
          {#if settings?.hasOAuthRefreshToken}
            <label class="checkbox"><input type="checkbox" bind:checked={form.clearOAuthRefreshToken} /> Remove saved refresh token</label>
          {/if}
          <p class="small muted">
            Microsoft: scope <span class="mono">https://outlook.office.com/SMTP.Send offline_access</span>.
            Google: scope <span class="mono">https://mail.google.com/</span>.
            SMTP AUTH must be enabled on the mailbox.
          </p>
        {/if}
      {:else}
        <label class="field"><span>Webhook URL</span><input class="input mono" bind:value={form.webhookUrl} placeholder="https://hooks.example.com/sld" /></label>
        <div class="grid-2">
          <label class="field"><span>Authentication</span>
            <select class="select" bind:value={form.webhookAuth}>
              <option value="none">None</option>
              <option value="basic">Basic auth</option>
              <option value="bearer">Bearer token</option>
              <option value="apikey">API key header</option>
            </select>
          </label>
          {#if form.webhookAuth === 'apikey'}
            <label class="field"><span>API key header</span><input class="input" bind:value={form.webhookApiKeyHeader} placeholder="X-API-Key" /></label>
          {/if}
        </div>
        {#if form.webhookAuth === 'basic'}
          <label class="field"><span>Webhook username</span><input class="input" bind:value={form.webhookUsername} placeholder="sld-webhook" /></label>
        {/if}
        {#if form.webhookAuth !== 'none'}
          <label class="field"><span>{form.webhookAuth === 'basic' ? 'Webhook password' : 'Token / API key'}</span>
            <input class="input" type="password" bind:value={form.webhookSecret}
              placeholder={settings?.hasWebhookSecret ? 'saved secret present — leave blank to keep' : ''} />
          </label>
          {#if settings?.hasWebhookSecret}
            <label class="checkbox"><input type="checkbox" bind:checked={form.clearWebhookSecret} /> Remove saved webhook secret</label>
          {/if}
        {/if}
        <div class="grid-2">
          <label class="field"><span>HMAC secret (optional)</span>
            <input class="input" type="password" bind:value={form.webhookHmacSecret}
              placeholder={settings?.hasWebhookHmacSecret ? 'saved secret present — leave blank to keep' : 'sign webhook payloads'} />
          </label>
          <label class="field"><span>Signature header</span><input class="input" bind:value={form.webhookHmacHeader} placeholder="X-SLD-Signature" /></label>
        </div>
        {#if settings?.hasWebhookHmacSecret}
          <label class="checkbox"><input type="checkbox" bind:checked={form.clearWebhookHmacSecret} /> Remove saved HMAC secret</label>
        {/if}
        <p class="small muted">POST JSON: event, subject, body, occurredAt. With HMAC, signature covers <span class="mono">timestamp + "." + body</span> and is sent as <span class="mono">sha256=&lt;hex&gt;</span>.</p>
      {/if}

      <h3 style="margin-top:20px">Fallback alerts</h3>
      <p class="small muted" style="margin:0 0 8px">Used only when no enabled routing profile matches the event.</p>
      <div class="stack" style="gap:8px">
        <label class="checkbox"><input type="checkbox" bind:checked={form.notifyHealthFailed} /> Connector health failures</label>
        <label class="checkbox"><input type="checkbox" bind:checked={form.notifyDrift} /> Schema drift detection</label>
        <label class="checkbox"><input type="checkbox" bind:checked={form.notifyRecovered} /> Connector recovery</label>
      </div>

      <div class="row" style="margin-top:18px">
        <button class="btn primary" onclick={saveSettings} disabled={!canManage || saving}>{saving ? 'Saving…' : 'Save settings'}</button>
        <button class="btn" onclick={testNotification} disabled={!canTest || testing}>{testing ? 'Sending…' : 'Send test'}</button>
      </div>
      <p class="small muted" style="margin:10px 0 0">Last updated: {formatDate(settings?.updatedAt)}</p>
    </section>

    <section class="panel notification-outbox">
      <div class="spread" style="padding:12px 14px;border-bottom:1px solid var(--line)">
        <div>
          <strong>Outbox</strong>
          <span class="small muted"> · retries automatically, max 5 attempts</span>
        </div>
        <span class="badge">{outbox.length}</span>
      </div>
      {#if outbox.length === 0}
        <div class="empty" style="padding:24px">No notifications yet.</div>
      {:else}
        <DataTable headers={outboxHeaders} rows={outboxRows} size="short">
          <svelte:fragment slot="cell" let:cell let:row>
            {#if cell.key === 'status'}
              <Tag type={outboxStatusType(row.status)} size="sm">{row.status}</Tag>
            {:else if cell.key === 'event'}
              <div class="cell-stack"><span class="mono">{row.event}</span><span>{row.provider}</span></div>
            {:else if cell.key === 'subject'}
              <div class="cell-stack"><span>{row.subject}</span>{#if row.lastError}<span class="danger-text">{row.lastError}</span>{/if}</div>
            {:else if cell.key === 'action'}
              {#if row.status === 'failed'}
                <button class="btn" onclick={() => retryNotification(row.raw)} disabled={!canManage || !row.enabled} title={!row.enabled ? 'Enable notifications first' : 'Retry this notification'}>Retry</button>
              {/if}
            {:else}
              {cell.value}
            {/if}
          </svelte:fragment>
        </DataTable>
        <TablePager bind:page={outboxPage} total={allOutboxRows.length} pageSize={outboxPageSize} />
      {/if}
    </section>
  </div>

  <section class="panel notification-profiles" style="margin-top:12px">
    <div class="spread" style="padding:12px 14px;border-bottom:1px solid var(--line)">
      <div>
        <strong>Routing profiles</strong>
        <span class="small muted"> · events, recipients (SMTP) and custom subject/body per team</span>
      </div>
      {#if canManage}<button class="btn primary" onclick={openNewProfile}>New profile</button>{/if}
    </div>
    {#if profiles.length === 0}
      <div class="empty" style="padding:24px">No profiles yet. Without profiles, alerts use the delivery channel’s fallback settings.</div>
    {:else}
      <div class="profile-grid">
        {#each profiles as profile}
          <article class="panel profile-card">
            <div class="spread" style="align-items:flex-start">
              <div>
                <div class="row" style="flex-wrap:wrap">
                  <span class="badge {profile.enabled ? 'published' : 'draft'}">{profile.enabled ? 'enabled' : 'disabled'}</span>
                  <strong>{profile.name}</strong>
                </div>
                <span class="small muted">{settings?.provider === 'smtp' ? profile.recipients : 'via webhook'}</span>
              </div>
              <div class="row">
                {#if canTest}<button class="btn" type="button" onclick={() => testProfile(profile)} disabled={profileTesting}>Test</button>{/if}
                {#if canManage}
                  <button class="icon-btn" type="button" title="Edit profile" onclick={() => openEditProfile(profile)}><Icon name="edit" size={14} /></button>
                  <button class="icon-btn" type="button" title="Delete profile" onclick={() => deleteProfile(profile)}><Icon name="trash" size={14} /></button>
                {/if}
              </div>
            </div>
            <div class="tag-list" style="margin-top:8px">
              {#each profile.events as event}
                <span class="tag">{NOTIFICATION_EVENTS.find((item) => item.id === event)?.label || event}</span>
              {:else}
                <span class="tag">all events</span>
              {/each}
            </div>
            {#if profile.subjectTemplate}<div class="small muted" style="margin-top:7px">Subject: {profile.subjectTemplate}</div>{/if}
          </article>
        {/each}
      </div>
    {/if}
  </section>

  {#if profileOpen}
    <div class="modal-backdrop" use:dismissable={() => (profileOpen = false)}>
      <form class="modal profile-modal" onsubmit={saveProfile}>
        <header class="modal-head">
          <div>
            <h2>{profileEditing ? 'Edit notification profile' : 'New notification profile'}</h2>
            <p class="small muted" style="margin:4px 0 0">Route selected events to specific recipients with custom content.</p>
          </div>
          <button type="button" class="icon-btn" onclick={() => (profileOpen = false)}>×</button>
        </header>
        <div class="modal-body">
          {#if profileError}<div class="error-box">{profileError}</div>{/if}
          <div class="grid-2">
            <label class="field"><span>Name</span><input class="input" bind:value={profileForm.name} required placeholder="IT operations" /></label>
            {#if settings?.provider === 'smtp'}
              <label class="field"><span>Email recipients</span><input class="input" bind:value={profileForm.recipients} placeholder="it@example.com, line-a@example.com" /></label>
            {/if}
          </div>
          {#if settings?.provider === 'webhook'}
            <div class="notice-box">This profile uses the webhook transport. Email recipients are not used; subject/body become webhook payload fields.</div>
          {/if}
          <label class="checkbox"><input type="checkbox" bind:checked={profileForm.enabled} /> Enabled</label>
          <div class="field">
            <span>Events</span>
            <div class="grid-2" style="gap:6px">
              {#each NOTIFICATION_EVENTS as event}
                <label class="checkbox">
                  <input type="checkbox" checked={profileForm.events.includes(event.id)} onchange={() => toggleProfileEvent(event.id)} />
                  {event.label}
                </label>
              {/each}
            </div>
          </div>
          <label class="field"><span>Subject template (optional)</span><input class="input mono" bind:value={profileForm.subjectTemplate} placeholder={'[SLD] {{event}} · {{subject}}'} /></label>
          <label class="field"><span>Body template (optional)</span><textarea class="textarea mono" rows="7" bind:value={profileForm.bodyTemplate} placeholder={'{{body}}\n\nProfile: {{profile}}\nTime: {{time}}'}></textarea></label>
          <p class="small muted">
            Variables: <span class="mono">{'{{event}}'}</span>, <span class="mono">{'{{subject}}'}</span>,
            <span class="mono">{'{{body}}'}</span>, <span class="mono">{'{{profile}}'}</span>,
            <span class="mono">{'{{time}}'}</span>. Leave templates blank to use the default alert text.
          </p>
        </div>
        <footer class="modal-foot">
          {#if profileEditing && canTest}
            <button type="button" class="btn" onclick={() => profileEditing && testProfile(profileEditing)} disabled={profileTesting}>{profileTesting ? 'Queueing…' : 'Test profile'}</button>
          {/if}
          <button type="button" class="btn" onclick={() => (profileOpen = false)}>Cancel</button>
          <button class="btn primary" type="submit" disabled={profileSaving || !canManage}>{profileSaving ? 'Saving…' : 'Save profile'}</button>
        </footer>
      </form>
    </div>
  {/if}
{/if}

<style>
  .notification-layout { display: grid; grid-template-columns: minmax(0, 500px) minmax(0, 1fr); gap: 16px; align-items: start; }
  .delivery-panel > * + * { margin-top: 12px; }
  .delivery-panel .field { gap: 6px; }
  .delivery-panel .checkbox { margin: 2px 0; }
  .notification-outbox { overflow: hidden; }
  .cell-stack { display: flex; flex-direction: column; gap: 0.125rem; }
  .cell-stack span { color: var(--cds-text-secondary, #525252); font-size: 0.75rem; }
  .danger-text { color: var(--cds-text-error, #da1e28); }
  .smtp-grid { display: grid; grid-template-columns: minmax(0, 1.8fr) 110px; gap: 12px; }
  @media (max-width: 1100px) { .smtp-grid { grid-template-columns: 1fr 1fr; } }
  @media (max-width: 1000px) { .notification-layout { grid-template-columns: 1fr; } }
  @media (max-width: 650px) { .smtp-grid { grid-template-columns: 1fr; } }
  .notification-profiles { overflow: hidden; }
  .profile-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(280px, 1fr)); gap: 10px; padding: 12px; }
  .profile-card { padding: 12px; }
  .profile-modal { width: min(680px, calc(100vw - 32px)); }
</style>
