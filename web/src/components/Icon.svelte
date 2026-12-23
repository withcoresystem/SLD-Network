<script lang="ts">
  let {
    name,
    size = 18,
    strokeWidth = 1.8,
    class: className = '',
  }: { name: string; size?: number; strokeWidth?: number; class?: string } = $props()
</script>

<svg
  class={className}
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width={strokeWidth}
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"
>
  {#if name === 'overview'}
    <rect x="3" y="3" width="7" height="7" rx="1.4" />
    <rect x="14" y="3" width="7" height="7" rx="1.4" />
    <rect x="3" y="14" width="7" height="7" rx="1.4" />
    <rect x="14" y="14" width="7" height="7" rx="1.4" />
  {:else if name === 'templates'}
    <path d="m12 3 9 5-9 5-9-5 9-5Z" />
    <path d="m3 12 9 5 9-5" />
    <path d="m3 16 9 5 9-5" />
  {:else if name === 'print'}
    <path d="M7 8V3h10v5" />
    <rect x="4" y="8" width="16" height="9" rx="2" />
    <path d="M7 17v4h10v-4" />
    <path d="M17 11h.01" />
  {:else if name === 'connectors'}
    <ellipse cx="12" cy="5" rx="8" ry="3" />
    <path d="M4 5v7c0 1.7 3.6 3 8 3s8-1.3 8-3V5" />
    <path d="M4 12v7c0 1.7 3.6 3 8 3s8-1.3 8-3v-7" />
  {:else if name === 'notifications'}
    <rect x="3" y="5" width="18" height="14" rx="2" />
    <path d="m3 7 9 6 9-6" />
  {:else if name === 'users'}
    <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" />
    <circle cx="9" cy="7" r="4" />
    <path d="M22 21v-2a4 4 0 0 0-3-3.87" />
    <path d="M16 3.13a4 4 0 0 1 0 7.75" />
  {:else if name === 'branding'}
    <path d="M12 3a9 9 0 1 0 0 18h1.5a2.5 2.5 0 0 0 0-5H12a2 2 0 0 1 0-4h5a4 4 0 0 0 0-8h-5Z" />
    <circle cx="7.5" cy="10.5" r="1" />
    <circle cx="9.5" cy="6.5" r="1" />
    <circle cx="14" cy="6.5" r="1" />
  {:else if name === 'audit'}
    <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10Z" />
    <path d="m9 12 2 2 4-4" />
  {:else if name === 'chevronLeft'}
    <path d="m15 18-6-6 6-6" />
  {:else if name === 'chevronRight'}
    <path d="m9 18 6-6-6-6" />
  {:else if name === 'panelLeft'}
    <rect x="3" y="4" width="18" height="16" rx="2" />
    <path d="M9 4v16" />
  {:else if name === 'panelRight'}
    <rect x="3" y="4" width="18" height="16" rx="2" />
    <path d="M15 4v16" />
  {:else if name === 'fullscreen'}
    <path d="M8 3H5a2 2 0 0 0-2 2v3M16 3h3a2 2 0 0 1 2 2v3M8 21H5a2 2 0 0 1-2-2v-3M16 21h3a2 2 0 0 0 2-2v-3" />
  {:else if name === 'fullscreenExit'}
    <path d="M8 3v3a2 2 0 0 1-2 2H3M16 3v3a2 2 0 0 0 2 2h3M8 21v-3a2 2 0 0 0-2-2H3M16 21v-3a2 2 0 0 1 2-2h3" />
  {:else if name === 'info'}
    <circle cx="12" cy="12" r="9" />
    <path d="M12 11v5M12 8h.01" />
  {:else if name === 'help'}
    <circle cx="12" cy="12" r="9" />
    <path d="M9.1 9a3 3 0 1 1 5 2.2c-1 .7-2.1 1.2-2.1 2.8M12 17h.01" />
  {:else if name === 'plus'}
    <path d="M12 5v14M5 12h14" />
  {:else if name === 'minus'}
    <path d="M5 12h14" />
  {:else if name === 'x'}
    <path d="M18 6 6 18M6 6l12 12" />
  {:else if name === 'edit'}
    <path d="M12 20h9" />
    <path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z" />
  {:else if name === 'trash'}
    <path d="M3 6h18" />
    <path d="M8 6V4h8v2" />
    <path d="M19 6l-1 15H6L5 6" />
    <path d="M10 11v6M14 11v6" />
  {:else if name === 'folder'}
    <path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" />
  {:else if name === 'tag'}
    <path d="M20.6 13.4 13.4 20.6a2 2 0 0 1-2.8 0L3 13V3h10l7.6 7.6a2 2 0 0 1 0 2.8Z" />
    <circle cx="7.5" cy="7.5" r="1.2" />
  {:else if name === 'eye'}
    <path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Z" />
    <circle cx="12" cy="12" r="3" />
  {:else if name === 'eyeOff'}
    <path d="m3 3 18 18" />
    <path d="M10.6 5.2A10.7 10.7 0 0 1 12 5c6.5 0 10 7 10 7a18 18 0 0 1-2.2 3.1" />
    <path d="M6.2 6.2C3.5 8 2 12 2 12s3.5 7 10 7a10.5 10.5 0 0 0 5.8-1.8" />
  {:else if name === 'lock'}
    <rect x="4" y="10" width="16" height="11" rx="2" />
    <path d="M8 10V7a4 4 0 0 1 8 0v3" />
  {:else if name === 'unlock'}
    <rect x="4" y="10" width="16" height="11" rx="2" />
    <path d="M8 10V7a4 4 0 0 1 7.5-2" />
  {:else if name === 'duplicate'}
    <rect x="8" y="8" width="12" height="12" rx="2" />
    <path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2" />
  {:else if name === 'arrowUp'}
    <path d="M12 19V5M5 12l7-7 7 7" />
  {:else if name === 'arrowDown'}
    <path d="M12 5v14M19 12l-7 7-7-7" />
  {:else if name === 'undo'}
    <path d="M9 14 4 9l5-5" />
    <path d="M4 9h9a6 6 0 0 1 0 12h-3" />
  {:else if name === 'redo'}
    <path d="m15 14 5-5-5-5" />
    <path d="M20 9h-9a6 6 0 0 0 0 12h3" />
  {:else if name === 'text'}
    <path d="M5 6V4h14v2M12 4v16M8 20h8" />
  {:else if name === 'shape' || name === 'shapeRect'}
    <rect x="4" y="4" width="16" height="16" rx="1" />
  {:else if name === 'shapeRounded'}
    <rect x="4" y="4" width="16" height="16" rx="5" />
  {:else if name === 'shapeTriangle'}
    <path d="m12 4 9 16H3L12 4Z" />
  {:else if name === 'shapeDiamond'}
    <path d="m12 3 9 9-9 9-9-9 9-9Z" />
  {:else if name === 'shapePentagon'}
    <path d="m12 3 8 6-3 10H7L4 9l8-6Z" />
  {:else if name === 'shapeHexagon'}
    <path d="m8 4 8 0 4 8-4 8H8l-4-8 4-8Z" />
  {:else if name === 'shapeStar'}
    <path d="m12 3 2.7 5.5 6.1.9-4.4 4.3 1 6.1-5.4-2.9-5.4 2.9 1-6.1-4.4-4.3 6.1-.9L12 3Z" />
  {:else if name === 'shapeArrow'}
    <path d="M4 9h9V5l7 7-7 7v-4H4V9Z" />
  {:else if name === 'shapeLine'}
    <path d="M4 19 20 5" />
  {:else if name === 'circle' || name === 'shapeEllipse'}
    <circle cx="12" cy="12" r="8" />
  {:else if name === 'line'}
    <path d="M4 19 20 5" />
  {:else if name === 'sliders'}
    <path d="M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1" />
    <circle cx="15" cy="6" r="2" />
    <circle cx="9" cy="12" r="2" />
    <circle cx="17" cy="18" r="2" />
  {:else if name === 'icons'}
    <rect x="3" y="3" width="7" height="7" rx="1.5" />
    <circle cx="17.5" cy="6.5" r="3.5" />
    <path d="M6.5 14 10 20H3l3.5-6Z" />
    <rect x="14" y="14" width="7" height="7" rx="1.5" />
  {:else if name === 'barcode'}
    <path d="M4 5v14M7 5v14M10 5v14M14 5v14M17 5v14M20 5v14" />
  {:else if name === 'qr'}
    <rect x="3" y="3" width="7" height="7" />
    <rect x="14" y="3" width="7" height="7" />
    <rect x="3" y="14" width="7" height="7" />
    <path d="M14 14h3v3h-3zM20 14v2M20 20h1M14 20v1" />
  {:else if name === 'image'}
    <rect x="3" y="3" width="18" height="18" rx="2" />
    <circle cx="8.5" cy="8.5" r="1.5" />
    <path d="m21 15-5-5L5 21" />
  {:else if name === 'grid'}
    <path d="M3 9h18M3 15h18M9 3v18M15 3v18" />
  {:else if name === 'ruler'}
    <rect x="3" y="8" width="18" height="8" rx="1" />
    <path d="M7 8v3M11 8v3M15 8v3M19 8v3" />
  {:else if name === 'magnet'}
    <path d="M6 4v8a6 6 0 0 0 12 0V4h-4v8a2 2 0 0 1-4 0V4H6Z" />
    <path d="M6 8h4M14 8h4" />
  {:else if name === 'alignLeft'}
    <path d="M4 6h16M4 12h10M4 18h14" />
  {:else if name === 'alignCenter'}
    <path d="M4 6h16M7 12h10M5 18h14" />
  {:else if name === 'alignRight'}
    <path d="M4 6h16M10 12h10M6 18h14" />
  {:else if name === 'alignTop'}
    <path d="M6 4v16M12 4v10M18 4v14" />
  {:else if name === 'alignMiddle'}
    <path d="M6 4v16M12 7v10M18 5v14" />
  {:else if name === 'alignBottom'}
    <path d="M6 4v16M12 10v10M18 6v14" />
  {:else if name === 'search'}
    <circle cx="11" cy="11" r="7" />
    <path d="m20 20-4-4" />
  {:else if name === 'refresh'}
    <path d="M20 11a8 8 0 1 0 2 5" />
    <path d="M20 4v7h-7" />
  {:else if name === 'download'}
    <path d="M12 3v12" />
    <path d="m7 10 5 5 5-5" />
    <path d="M5 21h14" />
  {:else if name === 'settings'}
    <circle cx="12" cy="12" r="3" />
    <path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1-2.8 2.8-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.6V21h-4v-.1a1.7 1.7 0 0 0-1-1.6 1.7 1.7 0 0 0-1.9.3l-.1.1L4.2 17l.1-.1a1.7 1.7 0 0 0 .3-1.9 1.7 1.7 0 0 0-1.6-1H3v-4h.1a1.7 1.7 0 0 0 1.6-1 1.7 1.7 0 0 0-.3-1.9L4.2 7 7 4.2l.1.1a1.7 1.7 0 0 0 1.9.3 1.7 1.7 0 0 0 1-1.6V3h4v.1a1.7 1.7 0 0 0 1 1.6 1.7 1.7 0 0 0 1.9-.3l.1-.1L19.8 7l-.1.1a1.7 1.7 0 0 0-.3 1.9 1.7 1.7 0 0 0 1.6 1h.1v4H21a1.7 1.7 0 0 0-1.6 1Z" />
  {:else if name === 'filePlus'}
    <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z" />
    <path d="M14 2v6h6M12 12v6M9 15h6" />
  {:else if name === 'folderOpen'}
    <path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v1H3Z" />
    <path d="m3 10 2 10h14l2-10Z" />
  {:else if name === 'save'}
    <path d="M4 4h12l4 4v12H4Z" />
    <path d="M8 4v6h8V4M8 20v-6h8v6" />
  {:else if name === 'saveAs'}
    <path d="M4 4h10l4 4v8H4Z" />
    <path d="M8 4v6h6V4M8 16v-4h6v4M18 16h5M20.5 13.5v5" />
  {:else if name === 'agent'}
    <path d="M9 7V3M15 7V3M7 7h10v4a5 5 0 0 1-10 0ZM12 16v5" />
  {:else if name === 'copy'}
    <rect x="9" y="9" width="11" height="11" rx="2" />
    <path d="M5 15H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v1" />
  {:else if name === 'cut'}
    <circle cx="6" cy="6" r="2.5" />
    <circle cx="6" cy="18" r="2.5" />
    <path d="m8 8 12 12M20 4 8 16" />
  {:else if name === 'paste'}
    <path d="M9 4h6v3H9z" />
    <path d="M8 6H5a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-3" />
    <path d="M9 13h6M9 17h6" />
  {:else}
    <circle cx="12" cy="12" r="8" />
  {/if}
</svg>
