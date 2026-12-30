<script>
	import { TriangleAlert, X } from 'lucide-svelte';
	import toast, { useToaster } from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { fade, fly } from 'svelte/transition';
	import Logo from './ui/Logo.svelte';

	// Short messages from toast(). What went well is a small label, like the one of the Mac
	// app while it records. What went wrong is larger and stays longer.
	const { toasts, handlers } = useToaster({ success: { duration: 2000 }, error: { duration: 6000 } });
	const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
	const enter = (node) => (still ? fade(node, { duration: 150 }) : fly(node, { y: -16, duration: 200 }));

	// The newest comes first. Of what went well only the last one is shown, and not beside an
	// error that came after it.
	$: shown = $toasts.filter((t) => t.visible);
	$: errors = shown.filter((t) => t.type === 'error');
	$: others = shown[0]?.type === 'error' ? [] : shown.slice(0, 1);
</script>

<!-- svelte-ignore a11y-no-static-element-interactions -->
<div
	class="pointer-events-none fixed inset-x-0 top-[4.5rem] z-[60] flex flex-col items-center gap-2 px-4 lg:left-[var(--nav)] lg:top-4"
	on:mouseenter={handlers.startPause}
	on:mouseleave={handlers.endPause}
>
	<div class="contents" role="status">
		{#each others as t (t.id)}
			<p
				in:enter
				out:fade={{ duration: 150 }}
				class="pointer-events-auto flex min-h-11 max-w-md items-center gap-2.5 rounded-[1.375rem] border border-border bg-card py-2 pl-3.5 pr-5 font-semibold text-card-foreground shadow-lg"
			>
				<Logo size={20} />
				<span class="min-w-0 break-words">{t.message}</span>
			</p>
		{/each}
	</div>
	<div class="contents" role="alert">
		{#each errors as t (t.id)}
			<div
				in:enter
				out:fade={{ duration: 150 }}
				class="pointer-events-auto flex max-w-md items-start gap-3 rounded-xl border border-edge bg-card p-1.5 pl-4 text-card-foreground shadow-lg"
			>
				<TriangleAlert size={20} class="mt-3 shrink-0 text-warn" aria-hidden="true" />
				<p class="min-w-0 break-words py-2.5 font-semibold">{t.message}</p>
				<button
					type="button"
					aria-label={$_('common.close')}
					class="grid size-11 shrink-0 place-items-center rounded-lg hover:bg-secondary"
					on:click={() => toast.dismiss(t.id)}><X size={18} /></button
				>
			</div>
		{/each}
	</div>
</div>
