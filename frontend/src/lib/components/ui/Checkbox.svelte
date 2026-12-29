<script>
	export let checked = false;
	export let disabled = false;
	let className = '';
	export { className as class };
</script>

<input
	type="checkbox"
	bind:checked
	{disabled}
	on:change
	class="h-5 w-5 shrink-0 accent-[var(--primary)] disabled:cursor-not-allowed disabled:opacity-40 {className}"
	{...$$restProps}
/>
