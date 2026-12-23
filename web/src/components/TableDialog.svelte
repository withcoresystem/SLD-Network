<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'
  import type { TableCell, TableSpec, TemplateElement } from '../lib/types'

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
    onapply: (table: TableSpec) => void
    oncancel: () => void
  } = $props()

  const fallback: TableSpec = {
    columns: [40, 40],
    headerRows: 1,
    borderColor: '#111827',
    borderWidthMm: 0.2,
    cellPaddingMm: 1,
    rows: [
      { heightMm: 8, cells: [{ text: 'Header 1', bold: true }, { text: 'Header 2', bold: true }] },
      { heightMm: 8, cells: [{ text: '' }, { text: '' }] },
    ],
  }
  let table = $state<TableSpec>({ columns: [], rows: [], borderColor: '#111827', borderWidthMm: 0.2, cellPaddingMm: 1, headerRows: 0 })
  let activeCell = $state<{ row: number; col: number }>({ row: 0, col: 0 })
  let scope = $state<'header' | 'data' | 'cell' | 'all'>('cell')
  let field = $state('')

  const rows = $derived(table.rows || [])
  const columns = $derived(table.columns || [])
  const active = $derived(rows[activeCell.row]?.cells?.[activeCell.col] ?? null)

  onMount(() => {
    table = JSON.parse(JSON.stringify(element.table ?? fallback)) as TableSpec
  })

  function cellAt(row: number, col: number): TableCell | null {
    return table.rows?.[row]?.cells?.[col] ?? null
  }

  function addRow() {
    if (!table.rows) table.rows = []
    const cells: TableCell[] = Array.from({ length: table.columns?.length || 2 }, () => ({ text: '' }))
    table.rows.push({ heightMm: 8, cells })
    activeCell = { row: table.rows.length - 1, col: 0 }
  }

  function removeRow(index = activeCell.row) {
    if (!table.rows || table.rows.length <= 1) return
    table.rows.splice(Math.max(0, Math.min(index, table.rows.length - 1)), 1)
    activeCell = { row: Math.max(0, Math.min(activeCell.row, table.rows.length - 1)), col: activeCell.col }
  }

  function addColumn() {
    if (!table.columns) table.columns = []
    table.columns.push(20)
    for (const row of table.rows || []) row.cells.push({ text: '' })
  }

  function removeColumn(index = activeCell.col) {
    if (!table.columns || table.columns.length <= 1) return
    const at = Math.max(0, Math.min(index, table.columns.length - 1))
    table.columns.splice(at, 1)
    for (const row of table.rows || []) row.cells.splice(at, 1)
    activeCell = { row: activeCell.row, col: Math.max(0, Math.min(activeCell.col, table.columns.length - 1)) }
  }

  function updateCell(row: number, col: number, patch: Partial<TableCell>) {
    const cell = cellAt(row, col)
    if (cell) Object.assign(cell, patch)
  }

  function targetCells(): TableCell[] {
    const out: TableCell[] = []
    rows.forEach((row, ri) => {
      row.cells.forEach((cell, ci) => {
        const header = ri < (table.headerRows || 0)
        if (scope === 'all') out.push(cell)
        else if (scope === 'header' && header) out.push(cell)
        else if (scope === 'data' && !header) out.push(cell)
        else if (scope === 'cell' && ri === activeCell.row && ci === activeCell.col) out.push(cell)
      })
    })
    return out
  }

  function setHorizontal(align: string) {
    if (scope === 'header') table.headerAlign = align
    else if (scope === 'data') table.dataAlign = align
    else for (const cell of targetCells()) cell.align = align
  }

  function setVertical(align: string) {
    if (scope === 'header') table.headerVerticalAlign = align
    else if (scope === 'data') table.dataVerticalAlign = align
    else for (const cell of targetCells()) cell.verticalAlign = align
  }

  function setFontFamily(family: string) {
    for (const cell of targetCells()) cell.fontFamily = family
  }

  function setFontSize(size: number) {
    for (const cell of targetCells()) cell.fontSizePt = Math.max(4, Math.min(200, size))
  }

  function bumpFont(delta: number) {
    const base = active?.fontSizePt || element.style.fontSizePt || 8
    setFontSize(base + delta)
  }

  function insertToken(bind = false) {
    if (!field || !active) return
    if (bind) active.binding = { field }
    else active.text = `${active.text || ''}{{${field}}}`
    field = ''
  }

  function gridStyle() {
    const widths = (table.columns || []).map((width) => `minmax(120px, ${Math.max(1, width)}fr)`).join(' ')
    return `grid-template-columns: 52px ${widths};`
  }

  function cellStyle(cell: TableCell, rowIndex: number) {
    const header = rowIndex < (table.headerRows || 0)
    const align = cell.align || (header ? table.headerAlign : table.dataAlign) || 'left'
    const verticalAlign = cell.verticalAlign || (header ? table.headerVerticalAlign : table.dataVerticalAlign) || 'middle'
    const font = cell.fontFamily || element.style.fontFamily || 'Noto Sans'
    const size = cell.fontSizePt || element.style.fontSizePt || 8
    const color = cell.color || element.style.color || '#111827'
    const fill = cell.fill || (header ? '#eef2f7' : '#ffffff')
    return [
      `font-family:${font}`,
      `font-size:${Math.max(8, Math.round(size * 1.33))}px`,
      `color:${color}`,
      `background:${fill}`,
      `font-weight:${cell.bold || header ? 650 : 400}`,
      `text-align:${align}`,
      `height:${Math.max(44, Math.round((table.rows?.[rowIndex]?.heightMm || 8) * 3.2))}px`,
      `vertical-align:${verticalAlign}`,
    ].join(';')
  }

  function fitRows() {
    const total = (table.rows || []).length || 1
    const average = Math.max(4, Math.min(20, 40 / total))
    for (const row of table.rows || []) row.heightMm = Math.round(average * 10) / 10
  }

  function apply() {
    onapply(table)
  }
  function handleDialogKey(event: KeyboardEvent) {
    if (event.key === 'Escape' && !event.defaultPrevented) {
      event.preventDefault()
      oncancel()
    }
  }

</script>

<svelte:window onkeydown={handleDialogKey} />
<div class="modal-backdrop" onwheel={(e) => e.stopPropagation()} onclick={(e) => { if (e.target === e.currentTarget) oncancel() }}>
  <div class="modal table-dialog" role="dialog" tabindex="-1" aria-modal="true" aria-label="Edit table">
    <header class="modal-head">
      <div>
        <h2>Edit table</h2>
        <p class="small muted" style="margin:4px 0 0">Edit cell text and table dimensions. Use Field or type {'{{column}}'} to bind a cell. Header rows are bold and shaded.</p>
      </div>
      <button class="icon-btn" onclick={oncancel}>×</button>
    </header>
    <div class="modal-body table-dialog-body">
      <div class="tbl-toolbar">
        <div class="tbl-row">
          <button class="btn" onclick={addRow}>+ Row</button>
          <button class="btn" onclick={() => removeRow()}>− Row</button>
          <button class="btn" onclick={addColumn}>+ Column</button>
          <button class="btn" onclick={() => removeColumn()}>− Column</button>
          <select class="select tbl-field" bind:value={field}>
            <option value="">Field</option>
            {#each dataColumns as column}<option value={column}>{column}</option>{/each}
          </select>
          <button class="btn" disabled={!field} onclick={() => insertToken(true)}>Bind</button>
          <button class="btn" disabled={!field} onclick={() => insertToken(false)}>Token</button>
          <label class="field tbl-num" title="Header rows"><span>Header</span><input class="input" type="number" min="0" value={table.headerRows || 0} oninput={(e) => (table.headerRows = Math.max(0, Number(e.currentTarget.value)))} /></label>
          <label class="field tbl-color" title="Border colour"><span>Border</span><span class="tbl-swatch" style={`background:${table.borderColor || '#111827'}`}><input type="color" value={table.borderColor || '#111827'} oninput={(e) => (table.borderColor = e.currentTarget.value)} /></span></label>
          <label class="field tbl-num" title="Border width (mm)"><span>Width</span><input class="input" type="number" min="0.05" step="0.05" value={table.borderWidthMm || 0.2} oninput={(e) => (table.borderWidthMm = Number(e.currentTarget.value))} /></label>
          <label class="field tbl-num" title="Cell padding (mm)"><span>Pad</span><input class="input" type="number" min="0" step="0.1" value={table.cellPaddingMm ?? 1} oninput={(e) => (table.cellPaddingMm = Number(e.currentTarget.value))} /></label>
        </div>
        <div class="tbl-row tbl-scope-row">
          <div class="tbl-scopes">
            <button class="tbl-tab" class:active={scope === 'header'} onclick={() => (scope = 'header')}>Header</button>
            <button class="tbl-tab" class:active={scope === 'data'} onclick={() => (scope = 'data')}>Data</button>
            <button class="tbl-tab" class:active={scope === 'cell'} onclick={() => (scope = 'cell')}>Cell</button>
            <button class="tbl-tab" class:active={scope === 'all'} onclick={() => (scope = 'all')}>All cells</button>
          </div>
          <button class="icon-btn" title="Align left" onclick={() => setHorizontal('left')}><Icon name="alignLeft" size={14} /></button>
          <button class="icon-btn" title="Align centre" onclick={() => setHorizontal('center')}><Icon name="alignCenter" size={14} /></button>
          <button class="icon-btn" title="Align right" onclick={() => setHorizontal('right')}><Icon name="alignRight" size={14} /></button>
          <span class="tbl-sep"></span>
          <button class="icon-btn" title="Align top" onclick={() => setVertical('top')}><Icon name="alignTop" size={14} /></button>
          <button class="icon-btn" title="Align middle" onclick={() => setVertical('middle')}><Icon name="alignMiddle" size={14} /></button>
          <button class="icon-btn" title="Align bottom" onclick={() => setVertical('bottom')}><Icon name="alignBottom" size={14} /></button>
          <span class="tbl-sep"></span>
          <button class="btn" onclick={fitRows}>Fit rows</button>
          <select class="select tbl-font" title="Font family" onchange={(e) => setFontFamily(e.currentTarget.value)}>
            <option value="">All fonts</option>
            {#each fonts as font}<option value={font}>{font}</option>{/each}
          </select>
          <input class="input tbl-pt" type="number" step="0.5" title="Font size (pt)" placeholder="Pt" value={active?.fontSizePt || element.style.fontSizePt || 8} oninput={(e) => setFontSize(Number(e.currentTarget.value))} />
          <button class="btn" onclick={() => bumpFont(1)}>A+</button>
          <button class="btn" onclick={() => bumpFont(-1)}>A−</button>
        </div>
      </div>

      <div class="tbl-grid" style={gridStyle()}>
        <div class="tbl-corner">MM</div>
        {#each columns as width, colIndex}
          <div class="tbl-col">
            <input class="input" type="number" min="2" step="0.5" value={width} oninput={(e) => ((table.columns || [])[colIndex] = Math.max(2, Number(e.currentTarget.value)))} />
            <button class="mini-action" title="Remove column" onclick={() => removeColumn(colIndex)} disabled={columns.length <= 1}><Icon name="trash" size={11} /></button>
          </div>
        {/each}
        {#each rows as row, rowIndex}
          <div class="tbl-row-height">
            <input class="input" type="number" min="1" step="0.5" value={row.heightMm} oninput={(e) => (row.heightMm = Math.max(1, Number(e.currentTarget.value)))} />
          </div>
          {#each row.cells as cell, colIndex}
            <textarea
              class="tbl-cell"
              class:header={rowIndex < (table.headerRows || 0)}
              class:active={activeCell.row === rowIndex && activeCell.col === colIndex}
              rows="2"
              style={cellStyle(cell, rowIndex)}
              value={cell.text || ''}
              onfocus={() => (activeCell = { row: rowIndex, col: colIndex })}
              oninput={(e) => updateCell(rowIndex, colIndex, { text: e.currentTarget.value })}
            ></textarea>
          {/each}
        {/each}
      </div>
    </div>
    <footer class="modal-foot">
      <button class="btn" onclick={oncancel}>Cancel</button>
      <button class="btn primary" onclick={apply}>Apply</button>
    </footer>
  </div>
</div>

<style>
  .table-dialog { width: min(1040px, calc(100vw - 32px)); }
  .table-dialog-body { gap: 8px; }
  .tbl-toolbar { border-bottom: 1px solid var(--line); padding-bottom: 7px; display: flex; flex-direction: column; gap: 6px; }
  .tbl-row { display: flex; align-items: center; column-gap: 5px; row-gap: 6px; flex-wrap: wrap; }
  .tbl-row .btn, .tbl-row .input, .tbl-row .select {
    height: var(--control-h-sm); min-height: var(--control-h-sm);
    border-radius: var(--control-radius); font-size: var(--control-font-sm); padding: 3px 6px;
  }
  .tbl-row .btn { padding: 0 8px; }
  .tbl-row .field { display: flex; flex-direction: row; align-items: center; gap: 4px; }
  .tbl-row .field > span { font-size: 10px; line-height: 1; white-space: nowrap; }
  .tbl-field { width: 104px; }
  .tbl-font { width: 150px; }
  .tbl-pt { width: 58px; padding: 3px 5px; text-align: center; }
  .tbl-num { width: auto; }
  .tbl-num .input { width: 46px; padding: 3px 4px; text-align: center; }
  .tbl-color { width: auto; }
  .tbl-swatch { position: relative; display: inline-block; width: 38px; height: var(--control-h-sm); border: 1px solid var(--line); border-radius: var(--control-radius); background: #fff; overflow: hidden; }
  .tbl-swatch input { position: absolute; inset: 0; width: 100%; height: 100%; padding: 0; border: 0; opacity: 0; cursor: pointer; }
  .tbl-scope-row { align-items: center; }
  .tbl-scopes { display: inline-flex; border: 1px solid var(--line); border-radius: var(--control-radius); overflow: hidden; height: var(--control-h-sm); align-items: stretch; }
  .tbl-tab { border: 0; background: #fff; color: #667085; border-right: 1px solid var(--line); padding: 0 8px; font-size: var(--control-font-sm); display: inline-flex; align-items: center; }
  .tbl-scope-row .icon-btn { width: var(--control-h-sm); height: var(--control-h-sm); }
  .tbl-scope-row .btn { padding: 0 8px; }
  .tbl-tab:last-child { border-right: 0; }
  .tbl-tab.active { background: color-mix(in srgb, var(--brand) 8%, #fff); color: var(--brand); font-weight: 700; }
  .tbl-sep { width: 1px; height: 20px; background: var(--line); margin: 0 3px; }
  .tbl-grid { display: grid; gap: 1px; background: #d8dfe8; border: 1px solid #d8dfe8; max-height: calc(100vh - 330px); overflow: auto; }
  .tbl-corner, .tbl-col, .tbl-row-height { background: #f4f6f8; display: flex; align-items: center; justify-content: center; gap: 2px; padding: 3px; }
  .tbl-col .input, .tbl-row-height .input {
    width: 54px; height: 25px; padding: 2px 4px; font-size: 10.5px; text-align: center;
    background: #fff; border: 1px solid #dbe3ec; border-radius: 4px;
  }
  .tbl-corner { font-size: 9px; color: var(--muted); font-weight: 700; }
  .tbl-cell {
    border: 0; resize: vertical; min-height: 44px; padding: 7px; font: inherit; font-size: 11.5px;
    outline: none; line-height: 1.35; background: #fff;
  }
  .tbl-cell.header { background: #eef2f7; font-weight: 650; }
  .tbl-cell.active { box-shadow: inset 0 0 0 2px var(--brand); }
</style>
