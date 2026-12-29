<script>
	import { createEventDispatcher } from 'svelte';

	// A few choices of which one is always picked.
	export let options = []; // [{value, label}]
	export let value;
	export let label; // what is chosen, for screen readers
	export let joined = false; // as one control, for switching between views
	export let disabled = false;

	const dispatch = createEventDispatcher();

	function pick(picked) {
		if (picked === value) return;
		value = picked;
		dispatch('change', picked);
	}
</script>

<div
	role="group"
	aria-label={label}
	class={joined ? 'inline-flex rounded-lg border border-edge' : 'flex flex-wrap gap-2'}
>
	{#each options as option (option.value)}
		<button
			type="button"
			{disabled}
			aria-pressed={option.value === value}
			on:click={() => pick(option.value)}
			class="min-h-11 rounded-lg px-3.5 text-[0.9375rem] font-semibold transition-colors disabled:opacity-40 {joined
				? '-m-px'
				: 'border'} {option.value === value
				? 'border-primary bg-primary text-primary-foreground'
				: 'border-edge text-foreground hover:bg-secondary'}">{option.label}</button
		>
	{/each}
</div>
