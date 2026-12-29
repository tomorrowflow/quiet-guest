<script>
	import { afterUpdate } from 'svelte';
	import { ChevronDown } from 'lucide-svelte';

	export let value = undefined;
	export let disabled = false;
	let className = '';
	export { className as class };

	// Options in a slot are not there yet when Svelte picks the one for the value.
	let node;
	afterUpdate(() => {
		const index = [...node.options].findIndex((o) => (o.__value ?? o.value) === value);
		if (index >= 0 && node.selectedIndex !== index) node.selectedIndex = index;
	});

	const base =
		'w-full rounded-lg border border-edge bg-card px-3 text-[0.9375rem] text-foreground placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:opacity-50 min-h-11 appearance-none pr-9';
</script>

<div class="relative">
	<select bind:this={node} class="{base} {className}" bind:value {disabled} on:change {...$$restProps}>
		<slot />
	</select>
	<ChevronDown
		size={14}
		class="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground pointer-events-none"
	/>
</div>
