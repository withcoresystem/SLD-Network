<script lang="ts">
  import { onMount } from 'svelte'
  import Quill from 'quill'
  import 'quill/dist/quill.snow.css'
  import Icon from './Icon.svelte'
  import { deltaToRuns, normalizeColor, runsFromText, runsToDelta } from '../lib/rich'
  import type { TemplateElement, TemplateElementStyle, TextRun } from '../lib/types'

  let {
    element,
    fonts,
    dataColumns,
    onapply,
    oncancel,
  }: {
    element: TemplateElement
    fonts: string[]
    dataColumns: string[]
    onapply: (runs: TextRun[], text: string, stylePatch: Record<string, unknown>) => void
    oncancel: () => void
  } = $props()

  const SIZES = [6, 7, 8, 9, 10, 11, 12, 14, 16, 18, 20, 24, 28, 32, 36, 48, 72]
  let host = $state<HTMLDivElement>()
  let quill: Quill | null = null
  let savedRange: { index: number; length: number } | null = null
  let field = $state('')
  let lineSpacing = $state(1)
  let error = $state('')
  let alignValue = $state('left')
  let activeBold = $state(false)
  let activeItalic = $state(false)
  let activeUnderline = $state(false)
  let activeStrike = $state(false)
  let activeSub = $state(false)
  let activeSup = $state(false)
  let activeBullet = $state(false)
  let activeOrdered = $state(false)
  let activeAlign = $state('left')
  let activeFont = $state('Noto Sans')
  let activeSize = $state('10')
  let activeColor = $state('#111827')
  let activeHighlight = $state('#fff59d')

  function registerFormats() {
    const Q = Quill as unknown as { import: (name: string) => any; register: (mod: any, path?: boolean) => void }
    const Font = Q.import('attributors/style/font')
    Font.whitelist = fonts.length ? fonts : ['Noto Sans']
    Q.register(Font, true)
    if ((globalThis as unknown as { __sldQuillFormats?: boolean }).__sldQuillFormats) return
    const Size = Q.import('attributors/style/size')
    Size.whitelist = SIZES.map((size) => `${size}pt`)
    Q.register(Size, true)
    Q.register(Q.import('attributors/style/color'), true)
    Q.register(Q.import('attributors/style/background'), true)
    Q.register(Q.import('attributors/style/align'), true)
    ;(globalThis as unknown as { __sldQuillFormats?: boolean }).__sldQuillFormats = true
  }

  function updateFormatState() {
    if (!quill) return
    const range = quill.getSelection() ?? savedRange
    if (!range) return
    const format = quill.getFormat(range) as Record<string, unknown>
    activeBold = Boolean(format.bold)
    activeItalic = Boolean(format.italic)
    activeUnderline = Boolean(format.underline)
    activeStrike = Boolean(format.strike)
    activeSub = format.script === 'sub'
    activeSup = format.script === 'super'
    activeBullet = format.list === 'bullet'
    activeOrdered = format.list === 'ordered'
    activeAlign = (typeof format.align === 'string' ? format.align : alignValue) || 'left'
    activeFont = typeof format.font === 'string' ? format.font.replace(/^["']|["']$/g, '') : (element.style.fontFamily || 'Noto Sans')
    activeSize = typeof format.size === 'string' ? String(Number.parseFloat(format.size) || 10) : String(element.style.fontSizePt || 10)
    const color = normalizeColor(typeof format.color === 'string' ? format.color : '')
    activeColor = color || element.style.color || '#111827'
    const highlight = normalizeColor(typeof format.background === 'string' ? format.background : '')
    activeHighlight = highlight || '#fff59d'
  }

  function ensureRange() {
    if (!quill) return null
    if (!quill.hasFocus()) quill.focus()
    let range = quill.getSelection()
    if (!range && savedRange) {
      quill.setSelection(savedRange.index, savedRange.length, 'silent')
      range = savedRange
    }
    if (range) savedRange = { index: range.index, length: range.length }
    return range
  }

  function toggle(format: string) {
    if (!quill) return
    const range = ensureRange()
    if (!range) return
    const current = quill.getFormat(range)[format]
    quill.format(format, !current, 'user')
    savedRange = quill.getSelection() ?? savedRange
    updateFormatState()
  }

  function formatValue(format: string, value: unknown) {
    if (!quill) return
    const range = ensureRange()
    if (!range) return
    quill.format(format, value, 'user')
    savedRange = quill.getSelection() ?? savedRange
    if (format === 'align') alignValue = String(value)
    if (format === 'color') activeColor = String(value)
    if (format === 'background') activeHighlight = String(value)
    updateFormatState()
  }

  function toggleScript(kind: 'sub' | 'super') {
    if (!quill) return
    const range = ensureRange()
    if (!range) return
    const current = quill.getFormat(range).script
    quill.format('script', current === kind ? false : kind, 'user')
    savedRange = quill.getSelection() ?? savedRange
    updateFormatState()
  }

  function toggleList(list: 'bullet' | 'ordered') {
    if (!quill) return
    const range = ensureRange()
    if (!range) return
    const current = quill.getFormat(range).list
    quill.format('list', current === list ? false : list, 'user')
    savedRange = quill.getSelection() ?? savedRange
    updateFormatState()
  }

  function insertToken() {
    if (!quill || !field) return
    const range = ensureRange()
    if (!range) return
    quill.insertText(range.index, `{{${field}}}`, 'user')
    quill.setSelection(range.index + field.length + 4, 0, 'silent')
    field = ''
  }

  function apply() {
    if (!quill) {
      error = 'Rich text editor is not ready.'
      return
    }
    try {
      const delta = quill.getContents()
      const { runs, text } = deltaToRuns(delta as never)
      if (!text.trim()) {
        error = 'Rich text cannot be empty.'
        return
      }
      const safeRuns = runs.filter((run) => run && typeof run.text === 'string')
      onapply(safeRuns, text, { lineSpacing, align: alignValue })
    } catch (err) {
      error = `Could not apply rich text: ${err instanceof Error ? err.message : String(err)}`
    }
  }

  onMount(() => {
    lineSpacing = Number(element.style.lineSpacing || 1)
    alignValue = (element.style.align as string) || 'left'
    activeAlign = alignValue
    activeFont = element.style.fontFamily || 'Noto Sans'
    activeSize = String(element.style.fontSizePt || 10)
    activeColor = element.style.color || '#111827'
    if (!host) return
    try {
      registerFormats()
      host.innerHTML = ''
      quill = new Quill(host, {
        theme: 'snow',
        modules: { toolbar: false },
        placeholder: 'Type text…',
      })
      const base = element.style as TemplateElementStyle
      const root = quill.root
      root.style.fontFamily = base.fontFamily || 'Noto Sans'
      root.style.fontSize = `${base.fontSizePt || 10}pt`
      root.style.color = base.color || '#111827'
      root.style.lineHeight = String(lineSpacing)
      root.style.textAlign = alignValue
      const sourceRuns = (element.runs?.length ? element.runs : runsFromText(element.text || '', base as never))
        .filter((run) => run && typeof run.text === 'string')
      quill.setContents(runsToDelta(sourceRuns.length ? sourceRuns : [{ text: '' }]) as never, 'silent')
      quill.on('selection-change', (range) => {
        if (range) savedRange = { index: range.index, length: range.length }
        updateFormatState()
      })
      quill.on('text-change', (_delta, _old, source) => {
        if (source === 'user') updateFormatState()
      })
      quill.focus()
      quill.setSelection(Math.max(0, quill.getLength() - 1), 0, 'silent')
      updateFormatState()
    } catch (err) {
      error = `Could not open rich text editor: ${err instanceof Error ? err.message : String(err)}`
    }
  })
  function handleDialogKey(event: KeyboardEvent) {
    if (event.key === 'Escape' && !event.defaultPrevented) {
      event.preventDefault()
      oncancel()
    }
  }

</script>

<svelte:window onkeydown={handleDialogKey} />
<div class="modal-backdrop" onwheel={(e) => e.stopPropagation()} onclick={(e) => { if (e.target === e.currentTarget) oncancel() }}>
  <div class="modal rich-dialog" role="dialog" tabindex="-1" aria-modal="true" aria-label="Edit rich text">
    <header class="modal-head">
      <div>
        <h2>Edit rich text</h2>
        <p class="small muted" style="margin:4px 0 0">Select part of the text, then format it. Lists apply only to the selected lines.</p>
      </div>
      <button class="icon-btn" onclick={oncancel}>×</button>
    </header>
    <div class="modal-body rich-dialog-body">
      <div class="rt-toolbar" role="toolbar" aria-label="Rich text formatting">
        <div class="rt-row">
          <button class="rt-btn" class:active={activeBold} title="Bold" onmousedown={(e) => e.preventDefault()} onclick={() => toggle('bold')}><strong>B</strong></button>
          <button class="rt-btn" class:active={activeItalic} title="Italic" onmousedown={(e) => e.preventDefault()} onclick={() => toggle('italic')}><em>I</em></button>
          <button class="rt-btn" class:active={activeUnderline} title="Underline" onmousedown={(e) => e.preventDefault()} onclick={() => toggle('underline')}><span style="text-decoration:underline">U</span></button>
          <button class="rt-btn" class:active={activeStrike} title="Strikethrough" onmousedown={(e) => e.preventDefault()} onclick={() => toggle('strike')}><span style="text-decoration:line-through">S</span></button>
          <span class="rt-sep"></span>
          <select class="select rt-font" title="Font family" value={activeFont} onchange={(e) => formatValue('font', e.currentTarget.value)}>
            {#each fonts as font}<option value={font}>{font}</option>{/each}
          </select>
          <select class="select rt-size" title="Font size" value={activeSize} onchange={(e) => formatValue('size', `${e.currentTarget.value}pt`)}>
            {#each SIZES as size}<option value={String(size)}>{size}</option>{/each}
          </select>
          <span class="rt-sep"></span>
          <select class="select rt-field" title="Insert field" bind:value={field}>
            <option value="">Field</option>
            {#each dataColumns as column}<option value={column}>{column}</option>{/each}
          </select>
          <button class="rt-btn wide" title="Insert field token" onmousedown={(e) => e.preventDefault()} onclick={insertToken}>Token</button>
          <label class="rt-color" title="Text colour" style={`background:${activeColor}`}><input type="color" value={activeColor} oninput={(e) => formatValue('color', normalizeColor(e.currentTarget.value))} /></label>
          <button class="rt-btn" class:active={activeSub} title="Subscript" onmousedown={(e) => e.preventDefault()} onclick={() => toggleScript('sub')}>x₂</button>
          <button class="rt-btn" class:active={activeSup} title="Superscript" onmousedown={(e) => e.preventDefault()} onclick={() => toggleScript('super')}>x²</button>
        </div>
        <div class="rt-row">
          <button class="rt-btn" title="Clear formatting" onmousedown={(e) => e.preventDefault()} onclick={() => quill?.removeFormat(0, quill.getLength())}><Icon name="refresh" size={13} /></button>
          <label class="rt-color" title="Highlight" style={`background:${activeHighlight}`}><input type="color" value={activeHighlight} oninput={(e) => formatValue('background', normalizeColor(e.currentTarget.value))} /></label>
          <span class="rt-sep"></span>
          <button class="rt-btn" class:active={activeAlign === 'left'} title="Align left" onmousedown={(e) => e.preventDefault()} onclick={() => formatValue('align', 'left')}><Icon name="alignLeft" size={13} /></button>
          <button class="rt-btn" class:active={activeAlign === 'center'} title="Align centre" onmousedown={(e) => e.preventDefault()} onclick={() => formatValue('align', 'center')}><Icon name="alignCenter" size={13} /></button>
          <button class="rt-btn" class:active={activeAlign === 'right'} title="Align right" onmousedown={(e) => e.preventDefault()} onclick={() => formatValue('align', 'right')}><Icon name="alignRight" size={13} /></button>
          <span class="rt-sep"></span>
          <button class="rt-btn" class:active={activeBullet} title="Bulleted list" onmousedown={(e) => e.preventDefault()} onclick={() => toggleList('bullet')}>•</button>
          <button class="rt-btn" class:active={activeOrdered} title="Numbered list" onmousedown={(e) => e.preventDefault()} onclick={() => toggleList('ordered')}>1.</button>
          <span class="rt-sep"></span>
          <span class="small muted">Line height</span>
          <select class="select rt-line" value={String(lineSpacing)} onchange={(e) => {
            lineSpacing = Number(e.currentTarget.value)
            if (quill) quill.root.style.lineHeight = String(lineSpacing)
          }}>
            <option value="1">1.0</option><option value="1.15">1.15</option><option value="1.25">1.25</option><option value="1.5">1.5</option><option value="2">2.0</option>
          </select>
        </div>
      </div>
      {#if error}<p class="barcode-error">{error}</p>{/if}
      <div class="rt-editor" bind:this={host}></div>
    </div>
    <footer class="modal-foot">
      <button class="btn" onclick={oncancel}>Cancel</button>
      <button class="btn primary" onclick={apply}>Apply</button>
    </footer>
  </div>
</div>

<style>
  .rich-dialog { width: min(1040px, calc(100vw - 32px)); }
  .rich-dialog-body { gap: 8px; }
  .rt-toolbar { border-bottom: 1px solid var(--line); padding-bottom: 7px; display: flex; flex-direction: column; gap: 5px; }
  .rt-row { display: flex; align-items: center; gap: 3px; flex-wrap: wrap; }
  .rt-btn {
    border: 1px solid transparent; background: transparent; color: #475467; min-width: var(--control-h-sm); min-height: var(--control-h-sm); height: var(--control-h-sm);
    border-radius: var(--control-radius); display: inline-flex; align-items: center; justify-content: center; padding: 0 5px; font-size: 12px;
  }
  .rt-btn:hover { background: #f1f5f9; border-color: var(--line); }
  .rt-btn.active { background: color-mix(in srgb, var(--brand) 16%, #fff); border-color: color-mix(in srgb, var(--brand) 35%, #fff); color: var(--brand); }
  .rt-btn.wide { width: auto; padding: 0 7px; font-size: 10.5px; border-color: var(--line); background: #fff; }
  .rt-sep { width: 1px; height: 20px; background: var(--line); margin: 0 3px; }
  .rt-font { width: 150px; height: var(--control-h-sm); min-height: var(--control-h-sm); padding: 3px 6px; font-size: var(--control-font-sm); }
  .rt-size { width: 60px; height: var(--control-h-sm); min-height: var(--control-h-sm); padding: 3px 5px; font-size: var(--control-font-sm); }
  .rt-field { width: 110px; height: var(--control-h-sm); min-height: var(--control-h-sm); padding: 3px 5px; font-size: var(--control-font-sm); }
  .rt-line { width: 72px; height: var(--control-h-sm); min-height: var(--control-h-sm); padding: 3px 5px; font-size: var(--control-font-sm); }
  .rt-color { position: relative; width: 26px; height: var(--control-h-sm); min-height: var(--control-h-sm); border: 1px solid var(--line); border-radius: var(--control-radius); padding: 0; background: #fff; overflow: hidden; }
  .rt-color input { position: absolute; inset: 0; width: 100%; height: 100%; padding: 0; border: 0; opacity: 0; cursor: pointer; }
  .rt-editor {
    min-height: 430px; max-height: calc(100vh - 330px); overflow: auto; border: 1px solid #cfd8e3;
    border-radius: 6px; background: #fff;
  }
  .rt-editor :global(.ql-container) { border: 0; font: inherit; }
  .rt-editor :global(.ql-editor) { min-height: 430px; padding: 18px; font-size: 14px; line-height: inherit; }
  @media (max-width: 760px) {
    .rt-editor, .rt-editor :global(.ql-editor) { min-height: 300px; }
  }
</style>
