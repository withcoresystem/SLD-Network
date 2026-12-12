<script lang="ts">
  import DesignerShell from './DesignerShell.svelte'
  import type { User } from '../lib/types'

  let { templateId, permissions = [], user, onlogout, onback }: {
    templateId: string
    permissions?: string[]
    user?: User
    onlogout?: () => void
    onback: () => void
  } = $props()
</script>

<DesignerShell {templateId} {permissions} {user} {onlogout} {onback} />
