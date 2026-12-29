<script>
	import { ChevronsLeft, ChevronsRight } from 'lucide-svelte';

	export let page = 1;
	export let totalPages = 1;
	export let prevLabel = 'First';
	export let nextLabel = 'Last';

	$: pages = Array.from({ length: Math.min(7, totalPages) }, (_, i) =>
		totalPages <= 7
			? i + 1
			: page <= 4
			? i + 1
			: page >= totalPages - 3
			? totalPages - 6 + i
			: page - 3 + i
	);

	function go(p) {
		if (p >= 1 && p <= totalPages) page = p;
	}
</script>

{#if totalPages > 1}
	<div class="flex items-center justify-center flex-wrap gap-3 pt-6">
		<button
			on:click={() => go(1)}
			disabled={page === 1}
			class="flex items-center gap-1.5 min-h-11 px-3 rounded-lg hover:bg-secondary disabled:opacity-40 disabled:cursor-not-allowed transition-colors font-semibold text-[0.9375rem]"
		>
			<ChevronsLeft size={14} />
			{prevLabel}
		</button>

		<div class="flex items-center gap-1">
			{#each pages as p}
				<button
					on:click={() => go(p)}
					class="h-11 min-w-11 rounded-lg font-semibold transition-colors text-[0.9375rem] {p === page
						? 'bg-primary text-primary-foreground'
						: 'hover:bg-secondary'}"
				>
					{p}
				</button>
			{/each}
		</div>

		<button
			on:click={() => go(totalPages)}
			disabled={page === totalPages}
			class="flex items-center gap-1.5 min-h-11 px-3 rounded-lg hover:bg-secondary disabled:opacity-40 disabled:cursor-not-allowed transition-colors font-semibold text-[0.9375rem]"
		>
			{nextLabel}
			<ChevronsRight size={14} />
		</button>
	</div>
{/if}
