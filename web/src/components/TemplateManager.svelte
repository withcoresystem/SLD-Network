<script lang="ts">
  import { onMount } from 'svelte'
  import { api, ApiError } from '../lib/api'
  import Icon from './Icon.svelte'
  import { Button, PageHeader } from 'carbon-components-svelte'
  import { dismissable } from '../lib/dismissable'
  import { normalizeTemplateDoc } from '../lib/pages'
  import type { TemplateFolder, TemplateSummary, TemplateTag, User } from '../lib/types'
  import { pushToast } from '../lib/toast'

  let { permissions }: { permissions: string[] } = $props()
  const canWrite = $derived(permissions.includes('template.write'))
  const canPublish = $derived(permissions.includes('template.publish'))
  const canImport = $derived(permissions.includes('template.import'))
  const canDelete = $derived(permissions.includes('template.delete'))
  const canManageAccess = $derived(permissions.includes('user.manage'))
  let importInput = $state<HTMLInputElement | null>(null)

  let folders = $state<TemplateFolder[]>([])
  let tags = $state<TemplateTag[]>([])
  let templates = $state<TemplateSummary[]>([])
  let loading = $state(true)
  let error = $state('')
  $effect(() => { if (error) pushToast('error', 'Template error', error) })

  let query = $state('')
  let view = $state<'all' | 'favorites' | 'recent'>('all')
  let folderId = $state('')
  let selectedTag = $state('')
  let createOpen = $state(false)
  let createBusy = $state(false)
  let createError = $state('')
  let selected = $state<TemplateSummary | null>(null)
  let moveFolderId = $state('')
  let moving = $state(false)
  let folderFormOpen = $state(false)
  let folderName = $state('')
  let folderBusy = $state(false)
  let folderEditing = $state<TemplateFolder | null>(null)
  let folderEditName = $state('')
  let folderActionBusy = $state(false)
  let tagFormOpen = $state(false)
  let tagName = $state('')
  let tagBusy = $state(false)
  let tagEditing = $state<TemplateTag | null>(null)
  let tagEditName = $state('')
  let tagActionBusy = $state(false)
  let importBusy = $state(false)
  let codeImportOpen = $state(false)
  let codeImportFormat = $state('auto')
  let codeImportText = $state('')
  let codeImportName = $state('')
  let codeImportBusy = $state(false)
  let codeImportError = $state('')
  let codeImportWarnings = $state<string[]>([])
  let tagInput = $state('')
  let tagFocused = $state(false)
  let tagSaving = $state(false)
  let tagError = $state('')
  let tagSaveChain: Promise<void> = Promise.resolve()
  let deleting = $state(false)
  let favoriteBusy = $state(false)
  let descriptionDraft = $state('')
  let descriptionSaving = $state(false)
  let descriptionError = $state('')
  let thumbMode = $state<'thumb' | 'preview' | 'broken'>('thumb')
  let cardThumbModes = $state<Record<string, 'thumb' | 'preview' | 'broken'>>({})
  let folderAccessOpen = $state(false)
  let folderAccessFolder = $state<TemplateFolder | null>(null)
  let folderAccessUsers = $state<string[]>([])
  let folderAccessAllUsers = $state<User[]>([])
  let folderAccessBusy = $state(false)
  let folderAccessError = $state('')
  let searchTimer: ReturnType<typeof setTimeout> | undefined

  let newName = $state('')
  let newDescription = $state('')
  let newFolder = $state('')
  let newTags = $state('')

  const folderNames = $derived.by(() => {
    const map = new Map<string, string>()
    for (const f of folders) map.set(f.id, f.name)
    return map
  })

  const tagSuggestions = $derived.by(() => {
    if (!selected) return []
    const existing = new Set(selected.tags.map((tag) => tag.toLowerCase()))
    const query = tagInput.trim().toLowerCase()
    return tags
      .filter((tag) => !existing.has(tag.name.toLowerCase()) && (!query || tag.name.toLowerCase().includes(query)))
      .slice(0, 8)
  })

  const folderDepth = $derived.by(() => {
    const byId = new Map(folders.map((f) => [f.id, f]))
    const depth = new Map<string, number>()
    const walk = (id: string, d: number): number => {
      if (depth.has(id)) return depth.get(id)!
      const f = byId.get(id)
      if (!f?.parentId) {
        depth.set(id, d)
        return d
      }
      const parentDepth = walk(f.parentId, d + 1)
      const result = Math.max(0, parentDepth - 1)
      depth.set(id, result)
      return result
    }
    for (const f of folders) walk(f.id, 0)
    return depth
  })

  async function loadFolders() {
    try {
      folders = (await api.listFolders()).items
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    }
  }

  async function loadTags() {
    try {
      tags = (await api.listTags()).items
    } catch {
      tags = []
    }
  }

  async function loadTemplates() {
    loading = true
    error = ''
    cardThumbModes = {}
    try {
      if (view === 'recent') {
        templates = (await api.recentTemplates(60)).items
      } else {
        templates = (
          await api.listTemplates({
            q: query.trim() || undefined,
            folder: folderId || undefined,
            tag: selectedTag || undefined,
            favorite: view === 'favorites' ? true : undefined,
            limit: 100,
          })
        ).items
      }
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      loading = false
    }
  }

  function onSearch() {
    if (searchTimer) clearTimeout(searchTimer)
    searchTimer = setTimeout(loadTemplates, 250)
  }

  function chooseView(next: 'all' | 'favorites' | 'recent') {
    view = next
    folderId = ''
    selectedTag = ''
    query = ''
    loadTemplates()
  }

  function chooseFolder(id: string) {
    folderId = id
    view = 'all'
    selectedTag = ''
    loadTemplates()
  }

  function chooseTag(name: string) {
    selectedTag = selectedTag === name ? '' : name
    view = 'all'
    folderId = ''
    loadTemplates()
  }

  async function toggleFavorite(tpl: TemplateSummary, event: MouseEvent) {
    event.stopPropagation()
    try {
      await api.favorite(tpl.id, !tpl.favorite)
      tpl.favorite = !tpl.favorite
      templates = [...templates]
      if (selected?.id === tpl.id) selected.favorite = tpl.favorite
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    }
  }

  function openDesigner(id: string) {
    window.open(`/designer/${encodeURIComponent(id)}`, '_blank', 'noopener')
  }

  function openTemplate(tpl: TemplateSummary) {
    selected = tpl
    moveFolderId = tpl.folderId || ''
    tagInput = ''
    tagError = ''
    descriptionDraft = tpl.description || ''
    descriptionSaving = false
    descriptionError = ''
    thumbMode = tpl.thumbnailAssetId ? 'thumb' : 'preview'
  }

  function templatePreviewUrl(tpl: TemplateSummary, mode: 'thumb' | 'preview'): string {
    const version = encodeURIComponent(tpl.updatedAt || String(tpl.latestVersion || tpl.draftRevision || ''))
    if (mode === 'preview') {
      const query = tpl.latestVersion ? `version=${tpl.latestVersion}&v=${version}` : `draft=1&v=${version}`
      return `/api/v1/templates/${tpl.id}/preview.png?${query}`
    }
    return `/api/v1/templates/${tpl.id}/thumbnail?v=${version}`
  }

  function onThumbError() {
    thumbMode = thumbMode === 'thumb' ? 'preview' : 'broken'
  }

  function cardThumbMode(tpl: TemplateSummary): 'thumb' | 'preview' | 'broken' {
    return cardThumbModes[tpl.id] || (tpl.thumbnailAssetId ? 'thumb' : 'preview')
  }

  function cardThumbUrl(tpl: TemplateSummary): string {
    const mode = cardThumbMode(tpl)
    return templatePreviewUrl(tpl, mode === 'thumb' ? 'thumb' : 'preview')
  }

  function onCardThumbError(tpl: TemplateSummary) {
    const mode = cardThumbMode(tpl)
    cardThumbModes = { ...cardThumbModes, [tpl.id]: mode === 'thumb' ? 'preview' : 'broken' }
  }

  async function toggleSelectedFavorite() {
    if (!selected || favoriteBusy) return
    const id = selected.id
    const next = !selected.favorite
    favoriteBusy = true
    try {
      await api.favorite(id, next)
      if (selected?.id === id) selected = { ...selected, favorite: next }
      templates = templates.map((tpl) => (tpl.id === id ? { ...tpl, favorite: next } : tpl))
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      favoriteBusy = false
    }
  }

  async function saveDescription() {
    if (!selected || !canWrite) return
    const id = selected.id
    const value = descriptionDraft.trim()
    if (value === (selected.description || '')) return
    descriptionSaving = true
    descriptionError = ''
    try {
      const updated = await api.updateTemplate(id, { description: value })
      if (selected?.id === id) selected = { ...selected, description: updated.description }
      templates = templates.map((tpl) => (tpl.id === id ? { ...tpl, description: updated.description } : tpl))
    } catch (err) {
      descriptionError = err instanceof ApiError ? err.message : String(err)
    } finally {
      descriptionSaving = false
    }
  }

  function onDescriptionKeydown(event: KeyboardEvent) {
    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
      event.preventDefault()
      ;(event.currentTarget as HTMLTextAreaElement).blur()
    }
  }

  function queueTagSave(next: string[]) {
    if (!selected) return
    const tplId = selected.id
    const previous = selected.tags
    selected = { ...selected, tags: next }
    templates = templates.map((tpl) => (tpl.id === tplId ? { ...tpl, tags: next } : tpl))
    tagError = ''
    tagSaveChain = tagSaveChain.then(async () => {
      tagSaving = true
      try {
        const updated = await api.updateTemplate(tplId, { tags: next })
        if (selected?.id === tplId) selected = { ...selected, tags: updated.tags }
        templates = templates.map((tpl) => (tpl.id === tplId ? { ...tpl, tags: updated.tags } : tpl))
        await loadTags()
      } catch (err) {
        tagError = err instanceof ApiError ? err.message : String(err)
        if (selected?.id === tplId) selected = { ...selected, tags: previous }
        templates = templates.map((tpl) => (tpl.id === tplId ? { ...tpl, tags: previous } : tpl))
      } finally {
        tagSaving = false
      }
    })
  }

  function addTag(raw: string) {
    if (!selected) return
    const name = raw.trim().replace(/,+$/, '')
    if (!name) return
    if (selected.tags.some((tag) => tag.toLowerCase() === name.toLowerCase())) {
      tagInput = ''
      return
    }
    queueTagSave([...selected.tags, name])
    tagInput = ''
  }

  function removeTag(name: string) {
    if (!selected) return
    queueTagSave(selected.tags.filter((tag) => tag !== name))
  }

  function onTagKeydown(event: KeyboardEvent) {
    if (event.key === 'Enter' || event.key === ',') {
      event.preventDefault()
      addTag(tagInput)
      return
    }
    if (event.key === 'Backspace' && tagInput === '' && selected?.tags.length) {
      event.preventDefault()
      removeTag(selected.tags[selected.tags.length - 1])
    }
  }

  function openFolderAccess(folder: TemplateFolder, event: MouseEvent) {
    event.stopPropagation()
    folderAccessFolder = folder
    folderAccessOpen = true
    folderAccessError = ''
    folderAccessUsers = []
    void (async () => {
      try {
        if (folderAccessAllUsers.length === 0) {
          folderAccessAllUsers = (await api.listUsers()).items
        }
        folderAccessUsers = (await api.getFolderAccess(folder.id)).userIds
      } catch (err) {
        folderAccessError = err instanceof ApiError ? err.message : String(err)
      }
    })()
  }

  function toggleFolderAccessUser(id: string) {
    folderAccessUsers = folderAccessUsers.includes(id)
      ? folderAccessUsers.filter((userId) => userId !== id)
      : [...folderAccessUsers, id]
  }

  async function saveFolderAccess(event: SubmitEvent) {
    event.preventDefault()
    if (!folderAccessFolder) return
    folderAccessBusy = true
    folderAccessError = ''
    try {
      await api.setFolderAccess(folderAccessFolder.id, folderAccessUsers)
      folderAccessOpen = false
      folderAccessFolder = null
    } catch (err) {
      folderAccessError = err instanceof ApiError ? err.message : String(err)
    } finally {
      folderAccessBusy = false
    }
  }

  async function moveSelected() {
    if (!selected) return
    moving = true
    error = ''
    try {
      const updated = await api.updateTemplate(selected.id, { folderId: moveFolderId })
      selected = { ...selected, folderId: updated.folderId }
      templates = templates.map((tpl) => (tpl.id === updated.id ? { ...tpl, folderId: updated.folderId } : tpl))
      await loadTemplates()
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      moving = false
    }
  }

  function openSelected() {
    if (selected) openDesigner(selected.id)
  }

  async function createFolder(event: SubmitEvent) {
    event.preventDefault()
    if (!folderName.trim()) return
    folderBusy = true
    try {
      const f = await api.createFolder({ name: folderName.trim(), parentId: folderId || undefined })
      folders = [...folders, f]
      folderName = ''
      folderFormOpen = false
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      folderBusy = false
    }
  }

  function openFolderEdit(folder: TemplateFolder, event: MouseEvent) {
    event.stopPropagation()
    folderEditing = folder
    folderEditName = folder.name
  }

  async function saveFolderEdit(event: SubmitEvent) {
    event.preventDefault()
    if (!folderEditing || !folderEditName.trim()) return
    folderActionBusy = true
    try {
      await api.updateFolder(folderEditing.id, { name: folderEditName.trim(), sortOrder: folderEditing.sortOrder })
      folderEditing = null
      await Promise.all([loadFolders(), loadTemplates()])
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      folderActionBusy = false
    }
  }

  async function deleteFolder(folder: TemplateFolder, event: MouseEvent) {
    event.stopPropagation()
    if (!window.confirm(`Delete folder “${folder.name}”? Folder must be empty.`)) return
    folderActionBusy = true
    try {
      await api.deleteFolder(folder.id)
      if (folderId === folder.id) folderId = ''
      await Promise.all([loadFolders(), loadTemplates()])
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      folderActionBusy = false
    }
  }

  async function createTag(event: SubmitEvent) {
    event.preventDefault()
    if (!tagName.trim()) return
    tagBusy = true
    try {
      const tag = await api.createTag(tagName.trim())
      tags = [...tags, tag].sort((a, b) => a.name.localeCompare(b.name))
      tagName = ''
      tagFormOpen = false
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      tagBusy = false
    }
  }

  function openTagEdit(tag: TemplateTag, event: MouseEvent) {
    event.stopPropagation()
    tagEditing = tag
    tagEditName = tag.name
  }

  async function saveTagEdit(event: SubmitEvent) {
    event.preventDefault()
    if (!tagEditing || !tagEditName.trim()) return
    tagActionBusy = true
    try {
      const oldName = tagEditing.name
      const updated = await api.updateTag(tagEditing.id, tagEditName.trim())
      tags = tags.map((tag) => (tag.id === updated.id ? { ...updated, count: tag.count } : tag)).sort((a, b) => a.name.localeCompare(b.name))
      if (selectedTag === oldName) selectedTag = updated.name
      tagEditing = null
      await loadTemplates()
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      tagActionBusy = false
    }
  }

  async function deleteTag(tag: TemplateTag, event: MouseEvent) {
    event.stopPropagation()
    if (!window.confirm(`Delete tag “${tag.name}”? It will be removed from all templates.`)) return
    tagActionBusy = true
    try {
      await api.deleteTag(tag.id)
      tags = tags.filter((item) => item.id !== tag.id)
      if (selectedTag === tag.name) selectedTag = ''
      await loadTemplates()
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      tagActionBusy = false
    }
  }

  async function createTemplate(event: SubmitEvent) {
    event.preventDefault()
    if (!newName.trim()) return
    createBusy = true
    createError = ''
    try {
      const tpl = await api.createTemplate({
        name: newName.trim(),
        description: newDescription.trim(),
        folderId: newFolder || undefined,
        tags: newTags.split(',').map((t) => t.trim()).filter(Boolean),
      })
      templates = [tpl, ...templates]
      createOpen = false
      newName = ''
      newDescription = ''
      newTags = ''
      selected = tpl
      moveFolderId = tpl.folderId || ''
      await loadTags()
    } catch (err) {
      createError = err instanceof ApiError ? err.message : String(err)
    } finally {
      createBusy = false
    }
  }

  async function importTemplate(event: Event) {
    const input = event.currentTarget as HTMLInputElement
    const file = input.files?.[0]
    input.value = ''
    if (!file) return
    importBusy = true
    error = ''
    try {
      if (file.size > 8 * 1024 * 1024) throw new Error('File is larger than 8 MB')
      const text = await file.text()
      const parsed = JSON.parse(text) as Record<string, unknown>
      const hasPages = Array.isArray(parsed.pages) && parsed.pages.length > 0
      const hasLegacyElements = Array.isArray(parsed.elements)
      if (!parsed || typeof parsed !== 'object' || (!hasPages && !hasLegacyElements)) {
        throw new Error('Not a valid .sld label file')
      }
      const size = parsed.size as { widthMm?: number; heightMm?: number } | undefined
      if (!size || !Number(size.widthMm) || !Number(size.heightMm)) {
        throw new Error('Label size is missing or invalid')
      }
      const fallbackName = file.name.replace(/\.(sld|json)$/i, '')
      const name = String(parsed.name || fallbackName || 'Imported label').trim()
      const normalized = normalizeTemplateDoc(parsed)
      normalized.name = name
      const tpl = await api.createTemplate({ name, content: normalized, tags: ['imported'] })
      templates = [tpl, ...templates]
      selected = tpl
      moveFolderId = tpl.folderId || ''
      await loadTags()
    } catch (err) {
      error = err instanceof ApiError ? err.message : err instanceof Error ? err.message : String(err)
    } finally {
      importBusy = false
    }
  }

  async function importPrinterCode(event: Event) {
    event.preventDefault()
    codeImportBusy = true
    codeImportError = ''
    codeImportWarnings = []
    try {
      const res = await api.importPrinterCode({
        code: codeImportText,
        format: codeImportFormat,
        name: codeImportName.trim() || undefined,
      })
      templates = [res.template, ...templates]
      selected = res.template
      moveFolderId = res.template.folderId || ''
      codeImportWarnings = res.warnings ?? []
      if (codeImportWarnings.length === 0) {
        codeImportOpen = false
        codeImportText = ''
        codeImportName = ''
        codeImportFormat = 'auto'
      }
      await loadTags()
    } catch (err) {
      codeImportError = err instanceof ApiError ? err.message : err instanceof Error ? err.message : String(err)
    } finally {
      codeImportBusy = false
    }
  }

  function downloadTemplate(tpl: TemplateSummary, draft = false) {
    const opts = draft || !tpl.latestVersion ? { draft: true } : { version: tpl.latestVersion }
    window.location.assign(api.exportURL(tpl.id, opts))
  }

  async function archiveSelected() {
    if (!selected) return
    if (!window.confirm(`Archive “${selected.name}”? Published reprints stay available.`)) return
    try {
      await api.archiveTemplate(selected.id)
      selected.status = 'archived'
      templates = templates.map((t) => (t.id === selected?.id ? selected : t)).filter(Boolean) as TemplateSummary[]
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    }
  }

  async function deleteSelected() {
    if (!selected) return
    if (!window.confirm(`Delete “${selected.name}” permanently? This cannot be undone. Templates with print history must be archived instead.`)) return
    deleting = true
    try {
      await api.deleteTemplate(selected.id)
      templates = templates.filter((tpl) => tpl.id !== selected?.id)
      selected = null
      await Promise.all([loadTemplates(), loadTags()])
    } catch (err) {
      error = err instanceof ApiError ? err.message : String(err)
    } finally {
      deleting = false
    }
  }

  onMount(() => {
    Promise.all([loadFolders(), loadTags(), loadTemplates()])
  })
</script>

<PageHeader title="Templates" subtitle="Find, organize and publish labels across departments.">
  <svelte:fragment slot="actions">
    {#if canWrite}
    <div class="row">
      <input bind:this={importInput} type="file" accept=".sld,application/json" hidden onchange={importTemplate} disabled={importBusy} />
      <Button kind="tertiary" onclick={() => importInput?.click()} disabled={importBusy}>{importBusy ? 'Importing…' : 'Import .sld'}</Button>
      {#if canImport}
        <Button kind="tertiary" onclick={() => { codeImportOpen = true; codeImportError = ''; codeImportWarnings = [] }}>Import code</Button>
      {/if}
      <Button onclick={() => { createOpen = true; createError = '' }}>New template</Button>
    </div>
    {/if}
  </svelte:fragment>
</PageHeader>


<div class="template-layout">
  <aside class="panel filter-panel">
    <div class="filter-group">
      {#if canWrite}
        <button class="filter-item" onclick={() => { folderFormOpen = !folderFormOpen; folderName = '' }}>
          <span>+ New folder</span>
        </button>
        {#if folderFormOpen}
          <form class="stack" style="gap:6px;margin:6px 4px 10px" onsubmit={createFolder}>
            <input class="input" style="padding:7px 9px;font-size:12px" placeholder="Folder name" bind:value={folderName} />
            <button class="btn primary" style="padding:6px 9px;font-size:11px" disabled={folderBusy}>Create</button>
          </form>
        {/if}
      {/if}
    </div>

    <div class="filter-group">
      <div class="filter-title">Library</div>
      <button class="filter-item" class:active={view === 'all' && !folderId && !selectedTag} onclick={() => chooseView('all')}>
        <span>All templates</span>
      </button>
      <button class="filter-item" class:active={view === 'favorites'} onclick={() => chooseView('favorites')}>
        <span>Favorites</span>
      </button>
      <button class="filter-item" class:active={view === 'recent'} onclick={() => chooseView('recent')}>
        <span>Recent</span>
      </button>
    </div>

    <div class="filter-group">
      <div class="filter-title">Folders</div>
      <button class="filter-item" class:active={!folderId && view === 'all'} onclick={() => chooseFolder('')}>
        <span>Unfiled / all</span>
      </button>
      {#each folders as folder}
        <div class="filter-row" class:active={folderId === folder.id}>
          <button
            class="filter-item"
            style={`padding-left:${9 + (folderDepth.get(folder.id) ?? 0) * 12}px`}
            onclick={() => chooseFolder(folder.id)}
          >
            <span>{folder.name}</span>
          </button>
          {#if canWrite}
            <div class="filter-actions">
              {#if canManageAccess}
                <button class="mini-action" title="Configure folder access" onclick={(event) => openFolderAccess(folder, event)}>
                  <Icon name="users" size={13} />
                </button>
              {/if}
              <button class="mini-action" title="Rename folder" onclick={(event) => openFolderEdit(folder, event)}>
                <Icon name="edit" size={13} />
              </button>
              <button class="mini-action danger" title="Delete folder" onclick={(event) => deleteFolder(folder, event)}>
                <Icon name="trash" size={13} />
              </button>
            </div>
          {/if}
        </div>
      {/each}
    </div>

    <div class="filter-group">
      <div class="spread" style="margin-bottom:4px">
        <div class="filter-title" style="margin-bottom:0">Tags</div>
        {#if canWrite}
          <button class="mini-action" title="New tag" onclick={() => { tagFormOpen = !tagFormOpen; tagName = '' }}>
            <Icon name="plus" size={13} />
          </button>
        {/if}
      </div>
      {#if tagFormOpen}
        <form class="stack" style="gap:5px;margin:4px" onsubmit={createTag}>
          <input class="input" style="padding:5px 8px;font-size:11.5px" placeholder="Tag name" bind:value={tagName} />
          <button class="btn primary" style="padding:5px 8px;font-size:11px" disabled={tagBusy}>Create tag</button>
        </form>
      {/if}
      {#each tags as tag}
        <div class="filter-row" class:active={selectedTag === tag.name}>
          <button class="filter-item" onclick={() => chooseTag(tag.name)}>
            <span>{tag.name}</span>
            {#if tag.count}<span class="count">{tag.count}</span>{/if}
          </button>
          {#if canWrite}
            <div class="filter-actions">
              <button class="mini-action" title="Rename tag" onclick={(event) => openTagEdit(tag, event)}>
                <Icon name="edit" size={13} />
              </button>
              <button class="mini-action danger" title="Delete tag" onclick={(event) => deleteTag(tag, event)}>
                <Icon name="trash" size={13} />
              </button>
            </div>
          {/if}
        </div>
      {/each}
      {#if tags.length === 0}<span class="small muted">No tags yet</span>{/if}
    </div>
  </aside>

  <section>
    <div class="template-toolbar">
      <input class="input" placeholder="Search templates, tags, descriptions…" bind:value={query} oninput={onSearch} />
      <span class="badge">{templates.length} shown</span>
    </div>

    {#if loading}
      <div class="empty">Loading templates…</div>
    {:else if templates.length === 0}
      <div class="empty">
        <h3>No templates found</h3>
        <p class="small">Try another search or create a new template.</p>
      </div>
    {:else}
      <div class="template-grid">
        {#each templates as tpl}
          <div
            class="panel template-card"
            role="button"
            tabindex="0"
            onclick={() => openTemplate(tpl)}
            onkeydown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault()
                openTemplate(tpl)
              }
            }}
          >
            <div class="spread">
              <span class="badge {tpl.status}">{tpl.status}</span>
              <button
                class="icon-btn"
                title={tpl.favorite ? 'Remove favorite' : 'Add favorite'}
                onclick={(event) => toggleFavorite(tpl, event)}
              >
                <span class={tpl.favorite ? 'star' : 'star off'}>{tpl.favorite ? '★' : '☆'}</span>
              </button>
            </div>
            <div class="template-thumb">
              {#if cardThumbMode(tpl) !== 'broken'}
                <img
                  src={cardThumbUrl(tpl)}
                  alt={`${tpl.name} label preview`}
                  loading="lazy"
                  decoding="async"
                  onerror={() => onCardThumbError(tpl)}
                />
              {:else}
                Label preview
              {/if}
            </div>
            <div>
              <h3>{tpl.name}</h3>
              <p>{tpl.description || 'No description yet.'}</p>
            </div>
            <div class="tag-list">
              {#each tpl.tags as tag}<span class="tag">{tag}</span>{/each}
            </div>
            <div class="card-foot">
              <span class="small muted">
                {tpl.latestVersion ? `v${tpl.latestVersion}` : tpl.draftRevision ? `draft r${tpl.draftRevision}` : 'empty'}
              </span>
              <span class="small muted">{folderNames.get(tpl.folderId || '') || 'Unfiled'}</span>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </section>
</div>

{#if folderEditing}
  <div class="modal-backdrop" use:dismissable={() => (folderEditing = null)}>
    <form class="modal" onsubmit={saveFolderEdit}>
      <header class="modal-head">
        <h2>Rename folder</h2>
        <button type="button" class="icon-btn" onclick={() => (folderEditing = null)}>×</button>
      </header>
      <div class="modal-body">
        <label class="field"><span>Folder name</span><input class="input" bind:value={folderEditName} required /></label>
      </div>
      <footer class="modal-foot">
        <button type="button" class="btn" onclick={() => (folderEditing = null)}>Cancel</button>
        <button class="btn primary" type="submit" disabled={folderActionBusy}>Save</button>
      </footer>
    </form>
  </div>
{/if}

{#if tagEditing}
  <div class="modal-backdrop" use:dismissable={() => (tagEditing = null)}>
    <form class="modal" onsubmit={saveTagEdit}>
      <header class="modal-head">
        <h2>Rename tag</h2>
        <button type="button" class="icon-btn" onclick={() => (tagEditing = null)}>×</button>
      </header>
      <div class="modal-body">
        <label class="field"><span>Tag name</span><input class="input" bind:value={tagEditName} required /></label>
      </div>
      <footer class="modal-foot">
        <button type="button" class="btn" onclick={() => (tagEditing = null)}>Cancel</button>
        <button class="btn primary" type="submit" disabled={tagActionBusy}>Save</button>
      </footer>
    </form>
  </div>
{/if}

{#if createOpen}
  <div class="modal-backdrop" use:dismissable={() => (createOpen = false)}>
    <form class="modal" onsubmit={createTemplate}>
      <header class="modal-head">
        <div>
          <h2>New template</h2>
          <p class="muted small" style="margin:4px 0 0">Create metadata first, then design in a new tab.</p>
        </div>
        <button type="button" class="modal-close icon-btn" onclick={() => (createOpen = false)}>×</button>
      </header>
      <div class="modal-body">
        {#if createError}<div class="error-box">{createError}</div>{/if}
        <label class="field"><span>Name</span><input class="input" bind:value={newName} placeholder="Shipping label 4x6" /></label>
        <label class="field"><span>Description</span><textarea class="textarea" bind:value={newDescription} placeholder="Purpose, department or line"></textarea></label>
        <div class="grid-2">
          <label class="field">
            <span>Folder</span>
            <select class="select" bind:value={newFolder}>
              <option value="">Unfiled</option>
              {#each folders as f}<option value={f.id}>{f.name}</option>{/each}
            </select>
          </label>
          <label class="field"><span>Tags (comma separated)</span><input class="input" bind:value={newTags} placeholder="shipping, warehouse" /></label>
        </div>
      </div>
      <footer class="modal-foot">
        <button type="button" class="btn" onclick={() => (createOpen = false)}>Cancel</button>
        <button class="btn primary" type="submit" disabled={createBusy}>{createBusy ? 'Creating…' : 'Create template'}</button>
      </footer>
    </form>
  </div>
{/if}

{#if codeImportOpen}
  <div class="modal-backdrop" use:dismissable={() => (codeImportOpen = false)}>
    <form class="modal code-import-modal" onsubmit={importPrinterCode}>
      <header class="modal-head">
        <div>
          <h2>Import printer code</h2>
          <p class="muted small" style="margin:4px 0 0">Paste ZPL, EPL or TSPL source. Commands that cannot be represented are listed as warnings.</p>
        </div>
        <button type="button" class="icon-btn" onclick={() => (codeImportOpen = false)}>×</button>
      </header>
      <div class="modal-body">
        {#if codeImportError}<div class="error-box">{codeImportError}</div>{/if}
        {#if codeImportWarnings.length > 0}
          <div class="notice-box">
            <strong>Imported with {codeImportWarnings.length} warning{codeImportWarnings.length === 1 ? '' : 's'}</strong>
            <ul class="warning-list">
              {#each codeImportWarnings as warning}<li>{warning}</li>{/each}
            </ul>
          </div>
        {/if}
        <div class="grid-2">
          <label class="field"><span>Name (optional)</span><input class="input" bind:value={codeImportName} placeholder="Imported ZPL label" disabled={codeImportWarnings.length > 0} /></label>
          <label class="field"><span>Format</span>
            <select class="select" bind:value={codeImportFormat} disabled={codeImportWarnings.length > 0}>
              <option value="auto">Auto-detect</option>
              <option value="zpl">ZPL</option>
              <option value="epl">EPL</option>
              <option value="tspl">TSPL</option>
            </select>
          </label>
        </div>
        <label class="field"><span>Printer code</span>
          <textarea class="textarea mono code-input" rows="12" bind:value={codeImportText} placeholder="^XA&#10;^FO50,50^A0N,40,40^FDHELLO^FS&#10;^XZ" disabled={codeImportWarnings.length > 0}></textarea>
        </label>
      </div>
      <footer class="modal-foot">
        {#if codeImportWarnings.length > 0}
          <button type="button" class="btn primary" onclick={() => { codeImportOpen = false; codeImportWarnings = [] }}>Close</button>
        {:else}
          <button type="button" class="btn" onclick={() => (codeImportOpen = false)}>Cancel</button>
          <button class="btn primary" type="submit" disabled={codeImportBusy || !codeImportText.trim()}>{codeImportBusy ? 'Importing…' : 'Import'}</button>
        {/if}
      </footer>
    </form>
  </div>
{/if}

{#if folderAccessOpen && folderAccessFolder}
  <div class="modal-backdrop" use:dismissable={() => (folderAccessOpen = false)}>
    <form class="modal folder-access-modal" onsubmit={saveFolderAccess}>
      <header class="modal-head">
        <div>
          <h2>Folder access · {folderAccessFolder.name}</h2>
          <p class="muted small" style="margin:4px 0 0">Selected users can see this folder and its subfolders. Users with no folder access at all still see every template.</p>
        </div>
        <button type="button" class="icon-btn" onclick={() => (folderAccessOpen = false)}>×</button>
      </header>
      <div class="modal-body">
        {#if folderAccessError}<div class="error-box">{folderAccessError}</div>{/if}
        <div class="notice-box">
          Assign operators and designers to their department folders. Admin and IT always see every folder.
        </div>
        {#if folderAccessAllUsers.length === 0}
          <div class="empty">Loading users…</div>
        {:else}
          <div class="stack" style="gap:6px">
            {#each folderAccessAllUsers as user}
              <label class="panel access-user" class:active={folderAccessUsers.includes(user.id)}>
                <input
                  type="checkbox"
                  checked={folderAccessUsers.includes(user.id)}
                  onchange={() => toggleFolderAccessUser(user.id)}
                />
                <span class="access-user-text">
                  <strong>{user.displayName || user.username}</strong>
                  <span class="small muted">@{user.username}{user.roles.length ? ` · ${user.roles.map((role) => role.name).join(', ')}` : ''}</span>
                </span>
                {#if folderAccessUsers.includes(user.id)}<span class="badge published">allowed</span>{/if}
              </label>
            {/each}
          </div>
        {/if}
      </div>
      <footer class="modal-foot">
        <button type="button" class="btn" onclick={() => (folderAccessOpen = false)}>Cancel</button>
        <button class="btn primary" type="submit" disabled={folderAccessBusy}>{folderAccessBusy ? 'Saving…' : 'Save access'}</button>
      </footer>
    </form>
  </div>
{/if}

{#if selected}
  <div class="drawer-backdrop" use:dismissable={() => (selected = null)}></div>
  <aside class="drawer">
    <header class="drawer-head">
      <div>
        <div class="row" style="margin-bottom:7px">
          <span class="badge {selected.status}">{selected.status}</span>
          <span class="small muted">v{selected.latestVersion || 'draft'}</span>
        </div>
        <h2 style="margin:0">{selected.name}</h2>
        <p class="muted small" style="margin:5px 0 0">{descriptionDraft.trim() || 'No description yet.'}</p>
      </div>
      <div class="drawer-head-actions">
        <button
          class="icon-btn favorite-toggle"
          class:active={selected.favorite}
          title={selected.favorite ? 'Remove favorite' : 'Add favorite'}
          aria-label={selected.favorite ? 'Remove favorite' : 'Add favorite'}
          aria-pressed={selected.favorite}
          disabled={favoriteBusy}
          onclick={toggleSelectedFavorite}
        >
          <span class="star">{selected.favorite ? '★' : '☆'}</span>
        </button>
        <button class="icon-btn" onclick={() => (selected = null)}>×</button>
      </div>
    </header>
    <div class="drawer-body">
      <div class="drawer-thumb">
        {#if thumbMode !== 'broken'}
          <img
            src={templatePreviewUrl(selected, thumbMode)}
            alt={`${selected.name} preview`}
            decoding="async"
            onerror={onThumbError}
          />
        {:else}
          <div class="drawer-thumb-empty">
            <strong>No preview available</strong>
            <span class="small muted">Publish a version or open the designer to generate one.</span>
          </div>
        {/if}
      </div>
      <div class="description-editor">
        <div class="spread">
          <span class="small muted">Description</span>
          {#if descriptionSaving}<span class="small muted">Saving…</span>{/if}
        </div>
        {#if canWrite}
          <textarea
            class="textarea"
            rows="2"
            bind:value={descriptionDraft}
            onblur={saveDescription}
            onkeydown={onDescriptionKeydown}
            placeholder="Purpose, department or line"
          ></textarea>
          {#if descriptionError}
            <div class="small danger-text">{descriptionError}</div>
          {:else}
            <div class="small muted">Saves when you leave the field · Ctrl/⌘ + Enter</div>
          {/if}
        {:else}
          <p class="small muted" style="margin:0">{selected.description || 'No description.'}</p>
        {/if}
      </div>
      <div class="tag-editor">
        <div class="tag-list tag-edit-list">
          {#each selected.tags as tag}
            <span class="tag">
              {tag}
              {#if canWrite}
                <button type="button" class="tag-remove" title={`Remove ${tag}`} onclick={() => removeTag(tag)} disabled={tagSaving}>×</button>
              {/if}
            </span>
          {/each}
          {#if canWrite}
            <input
              class="tag-input"
              bind:value={tagInput}
              onkeydown={onTagKeydown}
              onfocus={() => (tagFocused = true)}
              onblur={() => setTimeout(() => (tagFocused = false), 150)}
              placeholder={selected.tags.length ? 'Add tag…' : 'Add tags…'}
              disabled={tagSaving}
            />
          {/if}
        </div>
        {#if tagError}<div class="small" style="color:var(--danger)">{tagError}</div>{/if}
        {#if canWrite && tagFocused && tagSuggestions.length > 0}
          <div class="tag-suggestions">
            {#each tagSuggestions as suggestion}
              <button
                type="button"
                class="tag-suggestion"
                onmousedown={(event) => event.preventDefault()}
                onclick={() => addTag(suggestion.name)}
              >
                <span>{suggestion.name}</span>
                {#if suggestion.count}<span class="small muted">{suggestion.count}</span>{/if}
              </button>
            {/each}
          </div>
        {/if}
        {#if !canWrite}<p class="small muted">Read-only tags.</p>{/if}
      </div>
      <div class="panel panel-pad">
        <div class="spread"><span class="muted small">Folder</span><strong>{folderNames.get(selected.folderId || '') || 'Unfiled'}</strong></div>
        <div class="spread" style="margin-top:10px"><span class="muted small">Latest version</span><strong>{selected.latestVersion || '—'}</strong></div>
        <div class="spread" style="margin-top:10px"><span class="muted small">Draft revision</span><strong>{selected.draftRevision || '—'}</strong></div>
      </div>
      {#if canWrite}
        <div class="field">
          <span>Move to folder</span>
          <div class="row">
            <select class="select" bind:value={moveFolderId}>
              <option value="">Unfiled</option>
              {#each folders as folder}<option value={folder.id}>{folder.name}</option>{/each}
            </select>
            <button class="btn" onclick={moveSelected} disabled={moving || (moveFolderId === (selected.folderId || ''))}>
              {moving ? 'Moving…' : 'Move'}
            </button>
          </div>
        </div>
      {/if}
      <div class="action-row">
        {#if canWrite}
          <button class="btn primary" onclick={openSelected}>Open designer</button>
        {/if}
        <button class="btn" onclick={() => selected && downloadTemplate(selected)}>
          Download {selected.latestVersion ? `v${selected.latestVersion}` : 'draft'}
        </button>
        {#if selected.latestVersion && selected.draftRevision}
          <button class="btn" onclick={() => selected && downloadTemplate(selected, true)}>Download draft</button>
        {/if}
      </div>
      <p class="small muted">Designer autosaves drafts; publish creates immutable versions with server-rendered thumbnails.</p>
      {#if (canPublish && selected.status !== 'archived') || canDelete}
        <div class="danger-gap"></div>
        <div class="danger-zone">
          <div>
            <h3>Danger zone</h3>
            <p class="small muted">These actions affect the template permanently.</p>
          </div>
          <div class="danger-actions">
            {#if canPublish && selected.status !== 'archived'}
              <button class="btn danger" onclick={archiveSelected}>Archive</button>
            {/if}
            {#if canDelete}
              <button class="btn danger" onclick={deleteSelected} disabled={deleting}>
                {deleting ? 'Deleting…' : 'Delete permanently'}
              </button>
            {/if}
          </div>
        </div>
      {/if}
    </div>
  </aside>
{/if}

<style>
  .filter-row { display: flex; align-items: center; border-radius: 7px; min-height: 30px; }
  .filter-row.active { background: color-mix(in srgb, var(--brand) 10%, #fff); }
  .filter-row.active .filter-item { color: var(--brand); font-weight: 700; }
  .filter-row .filter-item { flex: 1; min-width: 0; width: auto; background: transparent; }
  .filter-actions { flex: 0 0 auto; display: inline-flex; gap: 1px; padding-right: 4px; opacity: .35; transition: opacity 120ms ease; }
  .filter-row:hover .filter-actions, .filter-row.active .filter-actions { opacity: 1; }
  .mini-action {
    border: 0; background: transparent; color: #7b8798; width: 24px; height: 24px;
    border-radius: 5px; display: inline-flex; align-items: center; justify-content: center; padding: 0;
  }
  .mini-action:hover { background: #e8edf3; color: var(--ink); }
  .mini-action.danger:hover { background: #fef3f2; color: var(--danger); }
  .code-import-modal { width: min(720px, calc(100vw - 32px)); }
  .code-input { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 11.5px; line-height: 1.45; min-height: 190px; }
  .warning-list { margin: 6px 0 0; padding-left: 18px; font-size: 11.5px; }
  .warning-list li { margin: 2px 0; }
  .tag-editor { display: flex; flex-direction: column; gap: 6px; }
  .tag-edit-list { align-items: center; min-height: 30px; border: 1px solid var(--line); border-radius: 8px; padding: 5px 6px; background: #fff; }
  .tag-edit-list .tag { display: inline-flex; align-items: center; gap: 3px; }
  .drawer-head-actions { display: flex; align-items: center; gap: 6px; flex: 0 0 auto; }
  .favorite-toggle { color: #f1c21b; border-color: var(--line); }
  .favorite-toggle.active { background: #fff8e1; border-color: #f1c21b; }
  .favorite-toggle .star { font-size: 18px; line-height: 1; }
  .drawer-thumb {
    flex: 0 0 240px; min-height: 240px;
    border: 1px solid var(--line); background: #f4f4f4;
    display: flex; align-items: center; justify-content: center; overflow: hidden;
  }
  .drawer-thumb img { width: 100%; height: 100%; object-fit: contain; display: block; }
  .drawer-thumb-empty { display: flex; flex-direction: column; align-items: center; gap: 4px; padding: 12px; text-align: center; color: #8d8d8d; font-size: 12px; }
  .drawer-thumb-empty strong { color: #525252; font-size: 13px; }
  .description-editor { display: flex; flex-direction: column; gap: 4px; }
  .description-editor .textarea { min-height: 58px; resize: vertical; }
  .danger-text { color: #da1e28; }
  .action-row { display: flex; gap: 8px; }
  .action-row .btn { flex: 1 1 0; min-width: 0; white-space: nowrap; }
  .danger-gap { flex: 1 1 16px; min-height: 16px; }
  .danger-zone {
    display: flex; flex-direction: column; gap: 10px;
    padding: 12px; border: 1px solid #f1c7c2; background: #fff8f7;
  }
  .danger-zone h3 { margin: 0 0 3px; font-size: 12px; text-transform: uppercase; letter-spacing: .04em; color: #a2191f; }
  .danger-zone p { margin: 0; }
  .danger-actions { display: flex; gap: 8px; }
  .danger-actions .btn { flex: 1 1 0; min-width: 0; }
  .tag-remove { border: 0; background: transparent; color: #7b8798; cursor: pointer; padding: 0 1px; font-size: 13px; line-height: 1; }
  .tag-remove:hover { color: var(--danger); }
  .tag-input { border: 0; outline: 0; min-width: 90px; flex: 1 1 90px; font: inherit; font-size: 11.5px; padding: 2px 4px; background: transparent; }
  .tag-suggestions { display: flex; flex-wrap: wrap; gap: 4px; }
  .tag-suggestion { border: 1px solid var(--line); background: #f8fafc; border-radius: 999px; padding: 3px 8px; font-size: 10.5px; display: inline-flex; gap: 5px; align-items: center; cursor: pointer; }
  .tag-suggestion:hover { border-color: color-mix(in srgb, var(--brand) 40%, #fff); background: color-mix(in srgb, var(--brand) 6%, #fff); }
  .folder-access-modal { width: min(560px, calc(100vw - 32px)); }
  .access-user { display: flex; align-items: center; gap: 10px; padding: 9px 11px; cursor: pointer; }
  .access-user.active { border-color: color-mix(in srgb, var(--brand) 35%, #fff); background: color-mix(in srgb, var(--brand) 6%, #fff); }
  .access-user-text { display: flex; flex-direction: column; gap: 1px; min-width: 0; flex: 1 1 auto; }
</style>
