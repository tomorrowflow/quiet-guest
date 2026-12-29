<script>
	import { Search, X } from 'lucide-svelte';
	import { createEventDispatcher } from 'svelte';
	import { _ } from 'svelte-i18n';

	export let value = '';
	export let placeholder = '';
	let className = '';
	export { className as class };

	const dispatch = createEventDispatcher();

	function clear() {
		value = '';
		dispatch('clear');
	}
</script>

<div class="relative {className}">
	<Search
		size={15}
		class="absolute left-3.5 top-1/2 -translate-y-1/2 text-muted-foreground pointer-events-none"
	/>
	<input
		type="text"
		bind:value
		{placeholder}
		on:input
		on:keydown
		aria-label={placeholder}
		class="min-h-11 w-full rounded-lg border border-edge bg-card pl-10 pr-11 text-[0.9375rem] text-foreground placeholder:text-muted-foreground"
	/>
	{#if value}
		<button
			type="button"
			on:click={clear}
			title={$_('home.search.clear')}
			aria-label={$_('home.search.clear')}
			class="absolute right-1 top-1/2 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-lg text-muted-foreground hover:bg-secondary hover:text-foreground"
		>
			<X size={14} />
		</button>
	{/if}
</div>
