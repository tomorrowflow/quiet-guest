<script>
	import Button from './Button.svelte';

	export let variant = 'error'; // error | warning
	export let retryLabel = '';
</script>

<div
	role="alert"
	class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-lg border bg-card py-2.5 pl-4 pr-3 {variant ===
	'error'
		? 'border-live'
		: 'border-warn'}"
>
	<span class="min-w-0 flex-1 basis-60"><slot /></span>
	{#if retryLabel}<Button on:click>{retryLabel}</Button>{/if}
</div>
