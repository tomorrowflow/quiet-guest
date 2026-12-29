<script>
	export let title;
</script>

<svelte:head><title>{title} · Quiet Guest</title></svelte:head>

<div class="flex flex-wrap items-center justify-between gap-x-6 gap-y-4">
	<h1 class="text-4xl font-bold tracking-tight">{title}</h1>
	<div class="flex flex-wrap gap-2.5"><slot /></div>
</div>
