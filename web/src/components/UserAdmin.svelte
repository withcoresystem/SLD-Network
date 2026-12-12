<script lang="ts">
  import { onMount } from 'svelte'
  import {
    Button,
    Checkbox,
    Column,
    DataTable,
    Grid,
    InlineLoading,
    InlineNotification,
    Modal,
    PageHeader,
    PasswordInput,
    Row,
    Select,
    SelectItem,
    Tag,
    TextInput,
    Toggle,
  } from 'carbon-components-svelte'
  import { api, ApiError } from '../lib/api'
  import TablePager from './TablePager.svelte'
  import type { Role, User } from '../lib/types'
  import { pushToast } from '../lib/toast'

  let { currentUserId, permissions }: { currentUserId: string; permissions: string[] } = $props()
  const canManage = $derived(permissions.includes('user.manage'))

  let users = $state<User[]>([])
  let roles = $state<Role[]>([])
  let loading = $state(true)
  let error = $state('')
  let createOpen = $state(false)
  let createBusy = $state(false)
  let createError = $state('')
  let notice = $state('')
  $effect(() => { if (error) pushToast('error', 'Users error', error) })
  $effect(() => { if (notice) pushToast('success', 'Saved', notice) })

  let userPage = $state(1)
  let editingUser = $state<User | null>(null)
  let newPassword = $state('')
  let passwordBusy = $state(false)
  let passwordError = $state('')
  let passwordNotice = $state('')
  const pageSize = 50

  let form = $state({
    username: '',
    displayName: '',
    email: '',
    password: '',
    roles: ['operator'] as string[],
    primaryRole: 'operator',
    active: true,
  })

  const headers = [
    { key: 'name' as const, value: 'User' },
    { key: 'roles' as const, value: 'Roles', sort: false as const },
    { key: 'email' as const, value: 'Email' },
    { key: 'lastLogin' as const, value: 'Last login' },
    { key: 'status' as const, value: 'Status', sort: false as const },
    { key: 'actions' as const, value: '', sort: false as const },
  ]

  const allRows = $derived(users.map((user) => ({
    id: user.id,
    name: user.displayName || user.username,
    username: user.username,
    roles: user.roles,
    primaryRole: user.primaryRole,
    email: user.email || '—',
    lastLogin: user.lastLoginAt ? new Date(user.lastLoginAt).toLocaleString() : 'Never',
    status: user.active ? 'Active' : 'Disabled',
    active: user.active,
    raw: user,
  })))
  const rows = $derived(allRows.slice((userPage - 1) * pageSize, userPage * pageSize))

  async function load() {
    loading = true
    try {
      const [u, r] = await Promise.all([api.listUsers(), api.listRoles()])
      users = u.items
      roles = r.items
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      loading = false
    }
  }

  function resetForm() {
    form = { username: '', displayName: '', email: '', password: '', roles: ['operator'], primaryRole: 'operator', active: true }
    editingUser = null
    newPassword = ''
    passwordError = ''
    passwordNotice = ''
  }

  function openCreate() {
    resetForm()
    createError = ''
    createOpen = true
  }

  function openEdit(user: User) {
    editingUser = user
    createError = ''
    form = {
      username: user.username,
      displayName: user.displayName || '',
      email: user.email || '',
      password: '',
      roles: user.roles.map((role) => role.id),
      primaryRole: user.primaryRole || user.roles[0]?.id || 'operator',
      active: user.active,
    }
    newPassword = ''
    passwordError = ''
    passwordNotice = ''
    createOpen = true
  }

  async function deleteAccount(user: User) {
    if (!window.confirm(`Delete account “${user.displayName || user.username}”? This cannot be undone from the UI.`)) return
    error = ''
    try {
      await api.deleteUser(user.id)
      users = users.filter((candidate) => candidate.id !== user.id)
      notice = `Account ${user.username} deleted.`
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    }
  }

  function toggleRole(id: string) {
    const has = form.roles.includes(id)
    const next = has ? form.roles.filter((r) => r !== id) : [...form.roles, id]
    if (next.length === 0) return
    form.roles = next
    if (!next.includes(form.primaryRole)) form.primaryRole = next[0]
  }

  async function changePassword(event: SubmitEvent) {
    event.preventDefault()
    if (!editingUser) return
    passwordBusy = true
    passwordError = ''
    passwordNotice = ''
    try {
      await api.setPassword(editingUser.id, newPassword)
      newPassword = ''
      passwordNotice = `Password updated for ${editingUser.username}.`
    } catch (err) {
      passwordError = err instanceof ApiError ? err.message : String(err)
    } finally {
      passwordBusy = false
    }
  }

  async function saveUser(event?: SubmitEvent) {
    event?.preventDefault()
    createBusy = true
    createError = ''
    try {
      if (editingUser) {
        const user = await api.updateUser(editingUser.id, {
          displayName: form.displayName.trim(),
          email: form.email.trim(),
          active: form.active,
          roles: form.roles,
          primaryRole: form.primaryRole,
        })
        users = users.map((candidate) => candidate.id === user.id ? user : candidate)
        notice = `Account ${user.username} updated.`
      } else {
        const user = await api.createUser({
          username: form.username.trim(),
          displayName: form.displayName.trim(),
          email: form.email.trim(),
          password: form.password,
          roles: form.roles,
          primaryRole: form.primaryRole,
        })
        users = [...users, user]
        notice = `Account ${user.username} created.`
      }
      createOpen = false
      resetForm()
    } catch (err) {
      createError = err instanceof ApiError ? err.message : String(err)
    } finally {
      createBusy = false
    }
  }

  onMount(load)
</script>

<PageHeader title="Users & roles" subtitle="One account can combine several roles — ideal for small IT teams.">
  <svelte:fragment slot="actions">
    {#if canManage}
      <Button onclick={openCreate}>New user</Button>
    {/if}
  </svelte:fragment>
</PageHeader>

{#if loading}
  <InlineLoading description="Loading users" />
{:else}
  <Grid class="page-grid">
    <Row>
      <Column sm={4} md={8} lg={16}>
        <DataTable {headers} {rows} size="short">
          <svelte:fragment slot="cell" let:cell let:row>
            {#if cell.key === 'name'}
              <div class="user-cell">
                <strong>{cell.value}</strong>
                <span>@{row.username}{row.id === currentUserId ? ' · you' : ''}</span>
              </div>
            {:else if cell.key === 'roles'}
              <div class="tag-list">
                {#each row.roles as role}
                  <Tag type="blue" size="sm">{role.name}{role.id === row.primaryRole ? ' · primary' : ''}</Tag>
                {/each}
              </div>
            {:else if cell.key === 'status'}
              <Tag type={row.active ? 'green' : 'red'} size="sm">{cell.value}</Tag>
            {:else if cell.key === 'actions'}
              <div class="row-actions">
                {#if canManage}
                  <Button kind="tertiary" size="sm" onclick={() => openEdit(row.raw)}>Edit</Button>
                  {#if row.id !== currentUserId}
                    <Button kind="danger-tertiary" size="sm" onclick={() => deleteAccount(row.raw)}>Delete</Button>
                  {/if}
                {/if}
              </div>
            {:else}
              {cell.value}
            {/if}
          </svelte:fragment>
        </DataTable>
        <TablePager bind:page={userPage} total={allRows.length} pageSize={pageSize} />
      </Column>
    </Row>
  </Grid>
{/if}

<Modal
  bind:open={createOpen}
  modalHeading={editingUser ? 'Edit user' : 'New user'}
  modalLabel="Users & roles"
  primaryButtonText={createBusy ? 'Saving…' : (editingUser ? 'Save changes' : 'Create user')}
  secondaryButtonText="Cancel"
  primaryButtonDisabled={createBusy}
  hasForm
  formId="new-user-form"
  size="lg"
  on:click:button--secondary={() => (createOpen = false)}
>
  <form id="new-user-form" onsubmit={saveUser}>
    {#if createError}<InlineNotification kind="error" title="Create failed" subtitle={createError} lowContrast />{/if}
    <div class="field-grid two">
      <TextInput labelText="Username" bind:value={form.username} placeholder="operator1" disabled={!!editingUser} />
      <TextInput labelText="Display name" bind:value={form.displayName} placeholder="Operator One" />
    </div>
    <TextInput labelText="Email" type="email" bind:value={form.email} placeholder="operator@example.com" />
    {#if !editingUser}
      <PasswordInput labelText="Initial password" bind:value={form.password} placeholder="At least 10 characters" />
    {:else}
      <Toggle labelText="Account active" bind:toggled={form.active} />
    {/if}
    <fieldset class="role-fieldset">
      <legend>Roles</legend>
      <div class="role-grid">
        {#each roles as role}
          <Checkbox
            labelText={role.name}
            checked={form.roles.includes(role.id)}
            on:change={() => toggleRole(role.id)}
          />
        {/each}
      </div>
    </fieldset>
    <Select labelText="Primary role" bind:selected={form.primaryRole}>
      {#each form.roles as id}
        <SelectItem value={id} text={roles.find((r) => r.id === id)?.name ?? id} />
      {/each}
    </Select>
  </form>
  {#if editingUser}
    <section class="password-section">
      <h3>Change password</h3>
      <p class="small muted">
        {editingUser.id === currentUserId
          ? 'Set a new password for your account. Your current session stays signed in.'
          : 'Set a new password for this account. It takes effect immediately and signs out that user’s existing sessions.'}
      </p>
      <form class="password-form" onsubmit={changePassword}>
        <div class="password-field">
          <PasswordInput labelText="New password" bind:value={newPassword} placeholder="At least 10 characters" />
        </div>
        <Button kind="tertiary" type="submit" disabled={passwordBusy || newPassword.length < 10}>
          {passwordBusy ? 'Updating…' : 'Update password'}
        </Button>
      </form>
      {#if passwordError}
        <InlineNotification kind="error" title="Password not changed" subtitle={passwordError} lowContrast on:close={() => (passwordError = '')} />
      {/if}
      {#if passwordNotice}
        <InlineNotification kind="success" title="Password changed" subtitle={passwordNotice} lowContrast on:close={() => (passwordNotice = '')} />
      {/if}
    </section>
  {/if}
</Modal>

<style>
  .user-cell {
    display: flex;
    flex-direction: column;
    gap: 0.125rem;
  }
  .user-cell span {
    color: var(--cds-text-secondary, #525252);
    font-size: 0.75rem;
  }
  .tag-list {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
  }
  .row-actions {
    display: flex;
    gap: 0.25rem;
    flex-wrap: nowrap;
    white-space: nowrap;
    justify-content: flex-end;
  }
  .row-actions :global(.bx--btn) {
    flex: 0 0 4.625rem;
    width: 4.625rem;
    padding-inline: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }
  .password-section {
    margin-top: 1.5rem;
    padding-top: 1.25rem;
    border-top: 1px solid var(--cds-border-subtle, #e0e0e0);
  }
  .password-section h3 {
    margin: 0 0 0.25rem;
    font-size: 0.875rem;
    font-weight: 600;
  }
  .password-section > p {
    margin: 0 0 0.75rem;
  }
  .password-form {
    display: flex;
    align-items: flex-end;
    gap: 0.75rem;
  }
  .password-field {
    flex: 1;
    min-width: 0;
  }
  .password-form :global(.bx--form-item) {
    margin-bottom: 0;
  }
  .field-grid {
    display: grid;
    gap: 1rem;
    margin-bottom: 1rem;
  }
  .field-grid.two {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  :global(.bx--modal-content) form > :global(.bx--form-item) {
    margin-bottom: 1rem;
  }
  .role-fieldset {
    border: 0;
    padding: 0;
    margin: 0 0 1rem;
  }
  .role-fieldset legend {
    padding: 0;
    margin-bottom: 0.5rem;
    color: var(--cds-text-secondary, #525252);
    font-size: 0.75rem;
  }
  .role-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.5rem 1rem;
  }
  @media (max-width: 42rem) {
    .field-grid.two, .role-grid { grid-template-columns: 1fr; }
  }
</style>
