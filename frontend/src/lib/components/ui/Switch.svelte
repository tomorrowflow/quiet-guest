<script>
	import Checkbox from './Checkbox.svelte';

	export let checked = false;
	export let disabled = false;
	export let label = '';
</script>

<!-- svelte-ignore a11y-label-has-associated-control -->
<label class="flex min-h-11 cursor-pointer select-none items-center gap-2.5">
	<Checkbox bind:checked {disabled} on:change />
	{label}
</label>
