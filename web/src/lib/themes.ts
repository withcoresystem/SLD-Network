// Carbon G10 blue used across SLD-Network. The designer follows the same
// accent so canvas selection, rulers, grid and controls do not mix palettes.
export const CARBON_BRAND = '#0f62fe'
export const CARBON_BRAND_HOVER = '#0050e6'
const CARBON_BRAND_RGB = '15, 98, 254'

export function brandColor(): string {
  return CARBON_BRAND
}

export function brandRgba(alpha: number): string {
  return `rgba(${CARBON_BRAND_RGB}, ${alpha})`
}
