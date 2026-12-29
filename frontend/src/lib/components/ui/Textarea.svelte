<script>
	export let value = '';
	let className = '';
	export { className as class };

	const base =
		'w-full rounded-lg border border-edge bg-card px-3 text-[0.9375rem] text-foreground placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:opacity-50 resize-y py-2.5';
</script>

<textarea class="{base} {className}" bind:value on:input on:change {...$$restProps}></textarea>
