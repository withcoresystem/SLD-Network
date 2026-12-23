<script lang="ts">
  import { onMount } from 'svelte'
  import {
    Button,
    Checkbox,
    Column,
    ContainedList,
    ContainedListItem,
    Grid,
    InlineLoading,
    InlineNotification,
    Modal,
    NumberInput,
    PageHeader,
    PasswordInput,
    Row,
    Select,
    SelectItem,
    TextInput,
    Tile,
    Toggle,
  } from 'carbon-components-svelte'
  import { api, ApiError } from '../lib/api'
  import type { BackupRun, PendingRestoreInfo, ResticSnapshot, ResticStatus, RolePermissionMatrix, SystemSettings } from '../lib/types'
  import { pushToast } from '../lib/toast'

  let { permissions }: { permissions: string[] } = $props()
  const canManage = $derived(permissions.includes('settings.manage'))
  const canManageRoles = $derived(permissions.includes('role.manage'))
  const canReadBackups = $derived(permissions.includes('backup.read'))
  const canManageBackups = $derived(permissions.includes('backup.manage'))
  const canRestore = $derived(permissions.includes('backup.restore'))

  let settings = $state<SystemSettings>({
    sidecarPrintEnabled: false, sessionTimeoutMinutes: 15,
    retentionEnabled: false, retentionDays: 30, retentionCron: '0 2 * * *',
    backupEnabled: false, backupCron: '0 2 * * *', backupRepoPath: '', backupMountPoint: '',
    backupRepoPassword: '', backupRepoPasswordSet: false,
    backupProtocol: '', backupServer: '', backupShare: '', backupSmbUsername: '', backupSmbPassword: '',
    backupSmbPasswordSet: false, backupSecurity: 'sys', backupKerberosPrincipal: '', backupKerberosKeytab: '', backupKerberosPassword: '', backupKerberosPasswordSet: false,
    backupRetentionDaily: 7, backupRetentionWeekly: 4, backupRetentionMonthly: 12,
  })
  let savedSnapshot = $state('')
  let loading = $state(true)
  let saving = $state(false)
  let error = $state('')
  let notice = $state('')
  $effect(() => { if (error) pushToast('error', 'Settings error', error) })
  $effect(() => { if (notice) pushToast('success', 'Saved', notice) })

  let rbacOpen = $state(false)
  let rbacLoading = $state(false)
  let rbacSaving = $state(false)
  let rbacError = $state('')
  let rbac = $state<RolePermissionMatrix | null>(null)
  let rbacAssignments = $state<Record<string, string[]>>({})
  let retentionRunning = $state(false)
  let backups = $state<BackupRun[]>([])
  let backupRunning = $state(false)
  let wizardOpen = $state(false)
  let wizardSaving = $state(false)
  let wizardError = $state('')
  let wizard = $state<SystemSettings>({
    sidecarPrintEnabled: false, sessionTimeoutMinutes: 15,
    retentionEnabled: false, retentionDays: 30, retentionCron: '0 2 * * *',
    backupEnabled: false, backupCron: '0 2 * * *', backupRepoPath: '', backupMountPoint: '',
    backupRepoPassword: '', backupRepoPasswordSet: false,
    backupProtocol: '', backupServer: '', backupShare: '', backupSmbUsername: '', backupSmbPassword: '',
    backupSmbPasswordSet: false, backupSecurity: 'sys', backupKerberosPrincipal: '', backupKerberosKeytab: '', backupKerberosPassword: '', backupKerberosPasswordSet: false,
    backupRetentionDaily: 7, backupRetentionWeekly: 4, backupRetentionMonthly: 12,
  })
  let pendingRestore = $state<PendingRestoreInfo | null>(null)
  let discarding = $state(false)
  let resticStatus = $state<ResticStatus | null>(null)
  let resticSnapshots = $state<ResticSnapshot[]>([])
  let checkingRestic = $state(false)
  let resticLoading = $state(false)
  let restoringSnapshot = $state('')

  const dirty = $derived(savedSnapshot !== '' && JSON.stringify(settings) !== savedSnapshot)

  function formatDate(value?: string) {
    if (!value) return '—'
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
  }

  function formatSize(bytes: number) {
    if (bytes <= 0) return '0 B'
    if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`
    return `${(bytes / 1024 / 1024).toFixed(1)} MB`
  }

  function message(err: unknown) {
    return err instanceof ApiError ? err.message : err instanceof Error ? err.message : String(err)
  }

  async function load() {
    loading = true
    error = ''
    try {
      settings = { ...(await api.getSystemSettings()), backupRepoPassword: '', backupSmbPassword: '' }
      savedSnapshot = JSON.stringify(settings)
      if (canReadBackups) {
        backups = (await api.listBackups()).items
        pendingRestore = await api.getPendingRestore()
      }
    } catch (err) {
      error = message(err)
    } finally {
      loading = false
    }
    // Restic calls can take ~1s on a real repository; do not block page render.
    if (canReadBackups) void loadRestic()
  }

  async function save() {
    saving = true
    error = ''
    notice = ''
    try {
      settings = { ...(await api.updateSystemSettings({
        sidecarPrintEnabled: settings.sidecarPrintEnabled,
        sessionTimeoutMinutes: settings.sessionTimeoutMinutes,
        retentionEnabled: settings.retentionEnabled,
        retentionDays: settings.retentionDays,
        retentionCron: settings.retentionCron,
        backupEnabled: settings.backupEnabled,
        backupCron: settings.backupCron,
        backupRepoPath: settings.backupRepoPath,
        backupMountPoint: settings.backupMountPoint,
        backupRepoPassword: settings.backupRepoPassword || '',
        backupProtocol: settings.backupProtocol,
        backupServer: settings.backupServer,
        backupShare: settings.backupShare,
        backupSmbUsername: settings.backupSmbUsername,
        backupSmbPassword: settings.backupSmbPassword || '',
        backupSecurity: settings.backupSecurity,
        backupKerberosPrincipal: settings.backupKerberosPrincipal,
        backupKerberosKeytab: settings.backupKerberosKeytab,
        backupKerberosPassword: settings.backupKerberosPassword || '',
        backupRetentionDaily: settings.backupRetentionDaily,
        backupRetentionWeekly: settings.backupRetentionWeekly,
        backupRetentionMonthly: settings.backupRetentionMonthly,
      })), backupRepoPassword: '', backupSmbPassword: '' }
      savedSnapshot = JSON.stringify(settings)
      notice = 'Settings saved.'
    } catch (err) {
      error = message(err)
    } finally {
      saving = false
    }
  }

  function rolePermissions(roleId: string): string[] {
    return rbacAssignments[roleId] || []
  }

  function toggleRolePermission(roleId: string, permissionId: string) {
    if (roleId === 'admin') return
    const current = new Set(rolePermissions(roleId))
    if (current.has(permissionId)) current.delete(permissionId)
    else current.add(permissionId)
    rbacAssignments = { ...rbacAssignments, [roleId]: [...current].sort() }
  }

  async function refreshBackups() {
    try {
      backups = (await api.listBackups()).items
      await loadRestic()
    } catch (err) {
      error = message(err)
    }
  }

  async function loadRestic() {
    resticLoading = true
    try {
      const [statusResult, snapshotsResult] = await Promise.allSettled([
        api.getResticStatus(),
        api.listResticSnapshots(),
      ])
      if (statusResult.status === 'fulfilled') {
        resticStatus = statusResult.value
      } else {
        resticStatus = { available: false, mountOk: false, repoOk: false, error: message(statusResult.reason) }
      }
      resticSnapshots = snapshotsResult.status === 'fulfilled' ? snapshotsResult.value.items : []
    } finally {
      resticLoading = false
    }
  }

  async function checkResticNow() {
    checkingRestic = true
    error = ''
    notice = ''
    try {
      const result = await api.checkRestic()
      notice = result.output ? `Restic check passed: ${result.output.split('\n').slice(-1)[0]}` : 'Restic check passed.'
      await loadRestic()
    } catch (err) {
      error = message(err)
    } finally {
      checkingRestic = false
    }
  }

  async function restoreResticSnapshot(id: string) {
    restoringSnapshot = id
    error = ''
    notice = ''
    try {
      const result = await api.restoreRestic(id)
      notice = result.message
      pendingRestore = await api.getPendingRestore()
    } catch (err) {
      error = message(err)
    } finally {
      restoringSnapshot = ''
    }
  }

  async function runRetention() {
    retentionRunning = true
    error = ''
    notice = ''
    try {
      const result = await api.runRetention()
      notice = `Retention removed ${result.deleted} old records (${result.retentionDays} day window).`
    } catch (err) {
      error = message(err)
    } finally {
      retentionRunning = false
    }
  }

  async function runBackupNow() {
    backupRunning = true
    error = ''
    notice = ''
    try {
      const item = await api.runBackup()
      notice = `Backup created: ${item.fileName}.`
      backups = (await api.listBackups()).items
      await loadRestic()
    } catch (err) {
      error = message(err)
    } finally {
      backupRunning = false
    }
  }

  async function discardPending() {
    discarding = true
    error = ''
    notice = ''
    try {
      await api.discardPendingRestore()
      pendingRestore = await api.getPendingRestore()
      notice = 'Staged restore discarded.'
    } catch (err) {
      error = message(err)
    } finally {
      discarding = false
    }
  }

  function onProtocolChange() {
    if (wizard.backupProtocol === 'smb' && !wizard.backupSecurity.startsWith('krb5')) {
      wizard.backupSecurity = 'ntlmssp'
    }
    if (wizard.backupProtocol === 'nfs') {
      wizard.backupSecurity = 'sys'
    }
  }

  function openWizard() {
    wizard = { ...settings, backupRepoPassword: '' }
    wizardError = ''
    wizardOpen = true
  }

  async function saveWizard() {
    wizardSaving = true
    wizardError = ''
    try {
      const saved = await api.updateSystemSettings({
        sidecarPrintEnabled: wizard.sidecarPrintEnabled,
        sessionTimeoutMinutes: wizard.sessionTimeoutMinutes,
        retentionEnabled: wizard.retentionEnabled,
        retentionDays: wizard.retentionDays,
        retentionCron: wizard.retentionCron,
        backupEnabled: wizard.backupEnabled,
        backupCron: wizard.backupCron,
        backupRepoPath: wizard.backupRepoPath,
        backupMountPoint: wizard.backupMountPoint,
        backupRepoPassword: wizard.backupRepoPassword || '',
        backupProtocol: wizard.backupProtocol,
        backupServer: wizard.backupServer,
        backupShare: wizard.backupShare,
        backupSmbUsername: wizard.backupSmbUsername,
        backupSmbPassword: wizard.backupSmbPassword || '',
        backupSecurity: wizard.backupSecurity,
        backupKerberosPrincipal: wizard.backupKerberosPrincipal,
        backupKerberosKeytab: wizard.backupKerberosKeytab,
        backupKerberosPassword: wizard.backupKerberosPassword || '',
        backupRetentionDaily: wizard.backupRetentionDaily,
        backupRetentionWeekly: wizard.backupRetentionWeekly,
        backupRetentionMonthly: wizard.backupRetentionMonthly,
      })
      settings = { ...saved, backupRepoPassword: '', backupSmbPassword: '' }
      savedSnapshot = JSON.stringify(settings)
      if (wizard.backupProtocol === 'nfs' || wizard.backupProtocol === 'smb') {
        await api.prepareResticMount()
      }
      const status = await api.initRestic()
      resticStatus = status
      await loadRestic()
      wizardOpen = false
      notice = 'Restic repository is ready.'
    } catch (err) {
      wizardError = message(err)
    } finally {
      wizardSaving = false
    }
  }

  async function openRbac() {
    rbacOpen = true
    rbacLoading = true
    rbacError = ''
    try {
      rbac = await api.getRolePermissions()
      rbacAssignments = Object.fromEntries(
        rbac.roles.map((role) => [role.id, role.id === 'admin' ? rbac!.permissions.map((p) => p.id) : [...(rbac!.assignments[role.id] || [])]]),
      )
    } catch (err) {
      rbacError = message(err)
    } finally {
      rbacLoading = false
    }
  }

  async function saveRbac() {
    if (!rbac) return
    rbacSaving = true
    rbacError = ''
    try {
      for (const role of rbac.roles) {
        if (role.id === 'admin') continue
        await api.updateRolePermissions(role.id, rbacAssignments[role.id] || [])
      }
      rbac = await api.getRolePermissions()
      rbacOpen = false
      notice = 'Role permissions saved.'
    } catch (err) {
      rbacError = message(err)
    } finally {
      rbacSaving = false
    }
  }


  onMount(load)
</script>

<PageHeader title="Settings" subtitle="Site configuration for sessions, access control, optional printing, retention, and backup or restore." />

{#if pendingRestore?.pending}
  <InlineNotification
    kind="warning"
    title="Restore pending"
    subtitle={`A ${formatSize(pendingRestore.size)} bundle staged ${formatDate(pendingRestore.stagedAt)} will be applied on the next restart.`}
    lowContrast
    hideCloseButton
  >
    {#if canRestore}
      <Button slot="actions" kind="danger-tertiary" onclick={discardPending} disabled={discarding}>
        {discarding ? 'Discarding…' : 'Discard staged restore'}
      </Button>
    {/if}
  </InlineNotification>
{/if}

{#if loading}
  <InlineLoading description="Loading settings" />
{:else}
  <Grid class="page-grid">
    <Row>
      <Column sm={4} md={8} lg={16}>
        <h2 class="group-title">General</h2>
        <Tile>
          <div class="setting-row">
            <div class="setting-copy">
              <h3>Session timeout</h3>
              <p>Users are signed out after this period without keyboard or mouse activity. Activity extends the session up to the server’s absolute limit. New logins and activity use the updated value.</p>
            </div>
            <div class="setting-field">
              <NumberInput
                id="session-timeout"
                labelText="Minutes"
                min={5}
                max={1440}
                size="sm"
                value={settings.sessionTimeoutMinutes}
                disabled={!canManage || saving}
                on:change={(event) => (settings.sessionTimeoutMinutes = Number(event.detail) || 15)}
              />
            </div>
          </div>
        </Tile>

        {#if canManageRoles}
          <h2 class="group-title">Access control</h2>
          <Tile>
            <div class="setting-row">
              <div class="setting-copy">
                <h3>Advanced RBAC</h3>
                <p>Allow or deny individual permissions per role. Administrator permissions are implicit and cannot be edited.</p>
              </div>
              <Button class="permission-btn" kind="tertiary" onclick={openRbac}>Open permission matrix</Button>
            </div>
          </Tile>
        {/if}

        <h2 class="group-title">Printing</h2>
        <Tile>
          <div class="setting-row">
            <div class="setting-copy">
              <h3>Print protocol sidecar</h3>
              <p>Optional. Enables sidecar-based print protocols through agents. Off by default; when disabled, sidecar options are hidden from printer setup.</p>
            </div>
            <Toggle
              labelText="Print protocol sidecar"
              hideLabel
              labelA="Off"
              labelB="On"
              bind:toggled={settings.sidecarPrintEnabled}
              disabled={!canManage || saving}
            />
          </div>
        </Tile>

        <h2 class="group-title">Data &amp; storage</h2>
        <Tile>
          <div class="setting-row">
            <div class="setting-copy">
              <h3>Job payload retention</h3>
              <p>Server-side cleanup for old print jobs, events and batch datasets. Runs on a cron schedule and can also be triggered manually.</p>
            </div>
            <Toggle
              labelText="Job payload retention"
              hideLabel
              labelA="Off"
              labelB="On"
              bind:toggled={settings.retentionEnabled}
              disabled={!canManage || saving}
            />
          </div>
          <div class="field-grid two">
            <NumberInput
              labelText="Keep history for (days)"
              min={1}
              max={3650}
              size="sm"
              value={settings.retentionDays}
              disabled={!canManage || saving}
              on:change={(event) => (settings.retentionDays = Number(event.detail) || 30)}
            />
            <TextInput labelText="Retention cron" size="sm" bind:value={settings.retentionCron} placeholder="0 2 * * *" disabled={!canManage || saving} />
          </div>
          {#if canManage}
            <div class="action-line">
              <span class="hint">{dirty ? 'Save settings first to use these values.' : 'Cron uses server local time.'}</span>
              <Button onclick={runRetention} disabled={retentionRunning || dirty}>{retentionRunning ? 'Running…' : 'Run retention now'}</Button>
            </div>
          {/if}
        </Tile>

        {#if canReadBackups}
          <Tile>
            <div class="backup-tile">
            <div class="setting-row">
              <div class="setting-copy">
                <h3>Backup</h3>
              </div>
              <Toggle
                labelText="Backup"
                hideLabel
                labelA="Off"
                labelB="On"
                bind:toggled={settings.backupEnabled}
                disabled={!canManage || saving}
              />
            </div>
            <div class="field-grid two">
              <TextInput labelText="Protocol" size="sm" value={settings.backupProtocol ? settings.backupProtocol.toUpperCase() : 'Not configured'} disabled />
              <TextInput labelText="Server" size="sm" value={settings.backupServer} disabled />
            </div>
            <div class="field-grid two">
              <TextInput labelText="Share / export" size="sm" value={settings.backupShare} disabled />
              <TextInput labelText="Repository path" size="sm" value={settings.backupRepoPath} disabled />
            </div>
            <div class="field-grid two">
              <TextInput labelText="Backup cron" size="sm" bind:value={settings.backupCron} placeholder="0 2 * * *" disabled={!canManage || saving} />
              <p class="small muted backup-path-hint">
                Mount, fstab and SELinux are prepared by the Restic setup wizard.
              </p>
            </div>
            <div class="field-grid two">
              <NumberInput
                labelText="Keep daily"
                size="sm"
                min={0}
                max={3650}
                value={settings.backupRetentionDaily}
                disabled={!canManage || saving}
                on:change={(event) => (settings.backupRetentionDaily = Number(event.detail) || 0)}
              />
              <NumberInput
                labelText="Keep weekly"
                size="sm"
                min={0}
                max={3650}
                value={settings.backupRetentionWeekly}
                disabled={!canManage || saving}
                on:change={(event) => (settings.backupRetentionWeekly = Number(event.detail) || 0)}
              />
            </div>
            <div class="field-grid two">
              <NumberInput
                labelText="Keep monthly"
                size="sm"
                min={0}
                max={3650}
                value={settings.backupRetentionMonthly}
                disabled={!canManage || saving}
                on:change={(event) => (settings.backupRetentionMonthly = Number(event.detail) || 0)}
              />
              <div class="action-field">
                <Button kind="tertiary" onclick={checkResticNow} disabled={checkingRestic || dirty || saving}>
                  {checkingRestic ? 'Checking…' : 'Check repository'}
                </Button>
              </div>
            </div>
            {#if resticLoading && !resticStatus}
              <p class="small muted">Loading Restic status…</p>
            {:else if resticStatus}
              <p class="small muted">
                {resticStatus.available ? `Restic ${resticStatus.version || ''} · ${resticStatus.path || ''}` : 'Restic is not available'}
                {#if resticStatus.mountPoint} · mount {resticStatus.mountOk ? 'OK' : 'not mounted'}{/if}
                {#if resticStatus.repoOk} · repository OK{/if}
                {#if resticStatus.error} · {resticStatus.error}{/if}
              </p>
            {/if}

            <div class="action-line">
              {#if canManage}
                <Button kind="tertiary" onclick={openWizard}>Restic setup wizard</Button>
              {/if}
              {#if canManageBackups}
                <Button onclick={runBackupNow} disabled={backupRunning || dirty}>{backupRunning ? 'Running…' : 'Run backup now'}</Button>
              {/if}
            </div>
            {#if dirty && canManageBackups}
              <p class="hint">Save settings first to apply the repository before running a backup.</p>
            {/if}

            <ContainedList labelText="Recent backups" kind="on-page">
              {#if backups.length === 0}
                <ContainedListItem>No backups yet.</ContainedListItem>
              {:else}
                {#each backups.slice(0, 5) as item}
                  <ContainedListItem>
                    <div class="backup-row">
                      <div class="backup-copy">
                        <strong>{item.fileName}</strong>
                        <span>{item.destinationType} · {formatSize(item.bytes)} · {formatDate(item.createdAt)}</span>
                        {#if item.snapshotId}<span class="hint">snapshot {item.snapshotId.slice(0, 8)}</span>{/if}
                      </div>
                    </div>
                  </ContainedListItem>
                {/each}
              {/if}
            </ContainedList>
            <div class="action-line">
              <Button kind="tertiary" onclick={refreshBackups}>Refresh backups</Button>
            </div>

            <ContainedList labelText="Restic snapshots" kind="on-page">
              {#if resticLoading && resticSnapshots.length === 0}
                <ContainedListItem>Loading Restic snapshots…</ContainedListItem>
              {:else if resticSnapshots.length === 0}
                <ContainedListItem>No Restic snapshots found.</ContainedListItem>
              {:else}
                {#each resticSnapshots as snapshot}
                  <ContainedListItem>
                    <div class="backup-row">
                      <div class="backup-copy">
                        <strong>{snapshot.shortId || snapshot.id.slice(0, 8)}</strong>
                        <span>{formatDate(snapshot.time)}{snapshot.tags?.length ? ` · ${snapshot.tags.join(', ')}` : ''}</span>
                      </div>
                      {#if canRestore}
                        <Button
                          slot="action"
                          kind="ghost"
                          size="sm"
                          onclick={() => restoreResticSnapshot(snapshot.id)}
                          disabled={restoringSnapshot !== '' || dirty}
                        >
                          {restoringSnapshot === snapshot.id ? 'Staging…' : 'Restore'}
                        </Button>
                      {/if}
                    </div>
                  </ContainedListItem>
                {/each}
              {/if}
            </ContainedList>
            <div class="action-line">
              <Button kind="tertiary" onclick={loadRestic} disabled={checkingRestic || resticLoading || dirty}>Refresh snapshots</Button>
            </div>
            {#if dirty}<p class="hint">Save settings before restoring a Restic snapshot.</p>{/if}
            </div>
          </Tile>
        {/if}
      </Column>
    </Row>
  </Grid>

  {#if canManage}
    <div class="save-bar" class:dirty>
      <span class="small">{dirty ? 'Unsaved changes' : 'All changes saved'}</span>
      <Button onclick={save} disabled={saving || !dirty}>{saving ? 'Saving…' : 'Save settings'}</Button>
    </div>
  {:else}
    <InlineNotification kind="info" title="Read-only" subtitle="Settings are read-only for your role." lowContrast hideCloseButton />
  {/if}
{/if}

<Modal
  bind:open={wizardOpen}
  modalHeading="Restic setup wizard"
  modalLabel="Backup repository"
  primaryButtonText={wizardSaving ? 'Working…' : 'Save & initialize'}
  secondaryButtonText="Cancel"
  primaryButtonDisabled={wizardSaving}
  size="lg"
  hasScrollingContent
  on:click:button--primary={saveWizard}
  on:click:button--secondary={() => (wizardOpen = false)}
>
  {#if wizardError}<InlineNotification kind="error" title="Restic setup failed" subtitle={wizardError} lowContrast />{/if}
  <p class="hint">
    The first run initializes the repository. Later runs validate an existing repository and can change
    mount point, retention or schedule. Leave the password blank to keep the current repository password.
  </p>
  <div class="field-grid two">
    <Select labelText="Protocol" size="sm" bind:selected={wizard.backupProtocol} on:change={onProtocolChange}>
      <SelectItem value="" text="Direct repository path (advanced)" />
      <SelectItem value="nfs" text="NFS" />
      <SelectItem value="smb" text="SMB / CIFS" />
    </Select>
    <TextInput labelText="Backup cron" size="sm" bind:value={wizard.backupCron} placeholder="0 2 * * *" />
  </div>
  {#if wizard.backupProtocol === 'nfs' || wizard.backupProtocol === 'smb'}
    <div class="field-grid two">
      <TextInput labelText="Server (IP or DNS)" size="sm" bind:value={wizard.backupServer} placeholder="192.168.1.60" />
      <TextInput
        labelText={wizard.backupProtocol === 'nfs' ? 'NFS export path' : 'SMB share name'}
        size="sm"
        bind:value={wizard.backupShare}
        placeholder={wizard.backupProtocol === 'nfs' ? '/srv/sld-restic' : 'sld-restic'}
      />
    </div>
    <div class="field-grid two">
      <Select labelText="Security" size="sm" bind:selected={wizard.backupSecurity}>
        {#if wizard.backupProtocol === 'nfs'}
          <SelectItem value="sys" text="NFS sec=sys" />
        {:else}
          <SelectItem value="ntlmssp" text="Password (NTLMSSP)" />
          <SelectItem value="krb5" text="Kerberos sec=krb5" />
          <SelectItem value="krb5i" text="Kerberos sec=krb5i" />
          <SelectItem value="krb5p" text="Kerberos sec=krb5p" />
        {/if}
      </Select>
      {#if wizard.backupProtocol === 'smb' && !wizard.backupSecurity.startsWith('krb5')}
        <div class="checkbox-field">
          <span class="small muted">Kerberos requires host keytab/SSSD; password auth is legacy NTLMSSP.</span>
        </div>
      {/if}
    </div>
    {#if wizard.backupProtocol === 'smb' && wizard.backupSecurity === 'ntlmssp'}
      <div class="field-grid two">
        <TextInput labelText="SMB username" size="sm" bind:value={wizard.backupSmbUsername} />
        <PasswordInput
          labelText="SMB password"
          size="sm"
          bind:value={wizard.backupSmbPassword}
          placeholder={wizard.backupSmbPasswordSet ? 'Leave blank to keep current password' : 'SMB password'}
        />
      </div>
    {/if}
    {#if wizard.backupSecurity.startsWith('krb5')}
      <div class="field-grid two">
        <TextInput labelText="Kerberos principal" size="sm" bind:value={wizard.backupKerberosPrincipal} placeholder="sldbackup@CORESYSTEM.INT" />
        <TextInput labelText="Keytab path (preferred)" size="sm" bind:value={wizard.backupKerberosKeytab} placeholder="/etc/sld-network/backup.keytab" />
      </div>
      <div class="field-grid two">
        <PasswordInput
          labelText="Kerberos password fallback"
          size="sm"
          bind:value={wizard.backupKerberosPassword}
          placeholder={wizard.backupKerberosPasswordSet ? 'Leave blank to keep current password' : 'Only for lab; prefer keytab'}
        />
        <p class="small muted">Kerberos requires host keytab/SSSD (and rpc.gssd for NFS krb5). Prefer keytab over password.</p>
      </div>
    {/if}
    {#if wizard.backupProtocol === 'smb' && wizard.backupSecurity.startsWith('krb5')}
      <p class="hint">Kerberos SMB requires cifs.upcall and a valid keytab/ticket.</p>
    {/if}
    <p class="hint">
      SLD will mount <code>/mnt/sld-restic</code> with SELinux label
      <code>sld_backup_t</code>, write the managed fstab block, create
      <code>/mnt/sld-restic/repo</code>, then initialize Restic.
    </p>
  {:else}
    <TextInput labelText="Repository path" size="sm" bind:value={wizard.backupRepoPath} placeholder="/var/lib/sld-network/restic-repo" />
  {/if}
  <div class="field-grid two">
    <PasswordInput
      labelText="Restic repository password"
      size="sm"
      bind:value={wizard.backupRepoPassword}
      placeholder={wizard.backupRepoPasswordSet ? 'Leave blank to keep current password' : 'Set the Restic repository password'}
    />
    <div class="checkbox-field">
      <Checkbox labelText="Enable scheduled backup" bind:checked={wizard.backupEnabled} />
    </div>
  </div>
  <div class="field-grid two">
    <NumberInput labelText="Keep daily" size="sm" min={0} max={3650} value={wizard.backupRetentionDaily} on:change={(event) => (wizard.backupRetentionDaily = Number(event.detail) || 0)} />
    <NumberInput labelText="Keep weekly" size="sm" min={0} max={3650} value={wizard.backupRetentionWeekly} on:change={(event) => (wizard.backupRetentionWeekly = Number(event.detail) || 0)} />
  </div>
  <div class="field-grid two">
    <NumberInput labelText="Keep monthly" size="sm" min={0} max={3650} value={wizard.backupRetentionMonthly} on:change={(event) => (wizard.backupRetentionMonthly = Number(event.detail) || 0)} />
  </div>
  <p class="hint">
    Changing the repository path initializes a new repository; old snapshots remain in the previous repository.
  </p>
</Modal>

<Modal
  bind:open={rbacOpen}
  modalHeading="Advanced RBAC"
  modalLabel="Access control"
  primaryButtonText="Save permissions"
  secondaryButtonText="Cancel"
  primaryButtonDisabled={rbacSaving || rbacLoading}
  size="lg"
  hasScrollingContent
  on:click:button--primary={saveRbac}
  on:click:button--secondary={() => (rbacOpen = false)}
>
  <p class="hint">Check allow; uncheck deny. Administrator permissions are implicit and cannot be edited.</p>
  {#if rbacError}<InlineNotification kind="error" title="RBAC error" subtitle={rbacError} lowContrast />{/if}
  {#if rbacLoading}
    <InlineLoading description="Loading permissions" />
  {:else if rbac}
    <div class="rbac-wrap">
      <table class="bx--data-table bx--data-table--compact rbac-table">
        <thead>
          <tr>
            {#each rbac.roles as role}<th scope="col">{role.name}</th>{/each}
            <th scope="col">Permission</th>
          </tr>
        </thead>
        <tbody>
          {#each rbac.permissions as permission}
            <tr>
              {#each rbac.roles as role}
                <td class="rbac-cell">
                  <Checkbox
                    hideLabel
                    labelText={`${role.name}: ${permission.id}`}
                    checked={role.id === 'admin' || rolePermissions(role.id).includes(permission.id)}
                    disabled={role.id === 'admin'}
                    on:change={() => toggleRolePermission(role.id, permission.id)}
                  />
                </td>
              {/each}
              <td>
                <strong>{permission.id}</strong>
                <div class="hint">{permission.description}</div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</Modal>

<style>
  .group-title {
    margin: 1.5rem 0 0.5rem;
    font-size: 1rem;
    font-weight: 600;
  }
  .setting-row {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 2rem;
  }
  .setting-copy h3 {
    margin: 0 0 0.25rem;
    font-size: 0.875rem;
    font-weight: 600;
  }
  .setting-copy p {
    margin: 0;
    color: var(--cds-text-secondary, #525252);
    font-size: 0.875rem;
    max-width: 46rem;
    line-height: 1.42857;
  }
  .setting-field {
    flex: none;
    width: 10rem;
  }
  .field-grid {
    display: grid;
    gap: 1rem;
    margin-top: 1rem;
  }
  .field-grid.two {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .action-line {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 0.75rem;
    flex-wrap: wrap;
    margin-top: 1rem;
    margin-bottom: 1rem;
  }
  .action-line .hint { margin-inline-end: auto; }
  .action-line :global(.bx--btn),
  .action-field :global(.bx--btn),
  .save-bar :global(.bx--btn) {
    width: 13rem;
    min-width: 13rem;
  }
  .action-field {
    display: flex;
    align-items: flex-end;
    justify-content: flex-end;
  }
  .hint {
    color: var(--cds-text-secondary, #525252);
    font-size: 0.75rem;
    line-height: 1.4;
  }
  .checkbox-field {
    display: flex;
    align-items: flex-end;
    padding-bottom: 0.25rem;
  }
  .backup-path-hint { margin: -0.25rem 0 0.75rem; }
  .backup-tile {
    margin-top: 0.5rem;
  }
  .backup-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    width: 100%;
  }
  .backup-copy {
    display: flex;
    flex-direction: column;
    gap: 0.125rem;
    min-width: 0;
  }
  .backup-copy strong {
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .backup-copy span {
    color: var(--cds-text-secondary, #525252);
    font-size: 0.75rem;
  }
  .save-bar {
    position: sticky;
    bottom: 0;
    z-index: 5;
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 1rem;
    margin-top: 2rem;
    padding: 1rem 0;
    background: var(--cds-background, #f4f4f4);
    border-top: 1px solid var(--cds-border-subtle, #e0e0e0);
  }
  .save-bar.dirty .small {
    color: var(--cds-text-primary, #161616);
    font-weight: 600;
  }
  :global(.permission-btn) {
    width: 13rem;
    min-width: 13rem;
  }
  .rbac-wrap {
    max-height: 60vh;
    overflow: auto;
    margin-top: 1rem;
  }
  .rbac-table {
    width: 100%;
    table-layout: fixed;
  }
  .rbac-table th:not(:last-child) {
    text-align: center;
  }
  .rbac-cell {
    text-align: center;
    vertical-align: middle;
  }
  .rbac-cell :global(.bx--form-item) {
    align-items: center;
    width: 100%;
  }
  .rbac-cell :global(.bx--checkbox-wrapper) {
    margin-bottom: 0;
  }
  .rbac-table th:last-child,
  .rbac-table td:last-child {
    width: 34%;
    border-left: 1px solid var(--cds-border-subtle, #e0e0e0);
  }
  @media (max-width: 42rem) {
    .setting-row { flex-direction: column; gap: 1rem; }
    .setting-field { width: 100%; }
    .field-grid.two { grid-template-columns: 1fr; }
  }
</style>
