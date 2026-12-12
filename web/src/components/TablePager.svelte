<script lang="ts">
  import { Pagination } from 'carbon-components-svelte'

  let {
    page = $bindable(1),
    total,
    pageSize = 50,
  }: { page?: number; total: number; pageSize?: number } = $props()

  const pages = $derived(Math.max(1, Math.ceil(total / pageSize)))

  $effect(() => {
    if (page > pages) page = pages
    if (page < 1) page = 1
  })
</script>

{#if total > pageSize}
  <div class="table-pager">
    <Pagination
      page={page}
      pageSize={pageSize}
      totalItems={total}
      pageSizeInputDisabled
      on:change={(event) => {
        if (event.detail.page) page = event.detail.page
      }}
    />
  </div>
{/if}

<style>
  .table-pager {
    margin-top: 1rem;
  }
</style>
