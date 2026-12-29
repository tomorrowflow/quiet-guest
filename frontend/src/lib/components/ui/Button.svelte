<script>
	export let variant = 'primary'; // primary | secondary | ghost | danger
	export let type = 'button';
	export let disabled = false;
	export let href = null; // makes it a link
	let className = '';
	export { className as class };

	const base =
		'inline-flex min-h-11 shrink-0 items-center justify-center gap-2 rounded-lg border px-3.5 text-[0.9375rem] font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-40';

	const variants = {
		primary: 'border-primary bg-primary text-primary-foreground hover:opacity-85',
		secondary: 'border-edge bg-transparent text-foreground hover:bg-secondary',
		ghost: 'border-transparent bg-transparent text-foreground hover:bg-secondary',
		danger: 'border-live bg-live text-live-foreground hover:opacity-85'
	};
</script>

{#if href}
	<a {href} class="{base} {variants[variant]} {className}" {...$$restProps}><slot /></a>
{:else}
	<button {type} {disabled} class="{base} {variants[variant]} {className}" on:click {...$$restProps}>
		<slot />
	</button>
{/if}
