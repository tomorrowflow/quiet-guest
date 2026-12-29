<script>
	export let size = 'md'; // md (44px) | sm (36px)
	export let type = 'button';
	export let disabled = false;
	export let title = '';
	let className = '';
	export { className as class };

	const sizes = { md: 'h-11 w-11', sm: 'h-9 w-9' };
</script>

<button
	{type}
	{disabled}
	{title}
	aria-label={title}
	class="flex shrink-0 items-center justify-center rounded-lg text-foreground transition-colors hover:bg-secondary disabled:cursor-not-allowed disabled:opacity-40 {sizes[
		size
	]} {className}"
	on:click
	{...$$restProps}
>
	<slot />
</button>
