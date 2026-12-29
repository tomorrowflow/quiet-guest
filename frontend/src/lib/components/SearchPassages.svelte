<script>
	import { _ } from 'svelte-i18n';
	import { markHits, readerLink } from '$lib/search';
	import { formatPosition } from '$lib/dates';

	// Where a search was found in one transcript, below its row in the list.
	export let result; // {id, count, passages}, see searchTranscripts
	export let query;
	export let terms;
</script>

<ul class="mt-2">
	{#each result.passages as passage}
		<li>
			<a
				href={readerLink(result.id, query, passage.start)}
				class="-mx-2 grid grid-cols-[4.5rem_minmax(0,1fr)] gap-3 rounded-lg px-2 py-1.5 hover:bg-secondary"
			>
				<span class="tabular-nums text-live underline underline-offset-4">{formatPosition(passage.start)}</span>
				<span>
					{#if passage.speaker}<strong>{passage.speaker}</strong>{/if}
					{#each markHits(passage.text, terms) as piece}{#if piece.hit}<mark
								class="bg-hit text-foreground">{piece.text}</mark
							>{:else}{piece.text}{/if}{/each}
				</span>
			</a>
		</li>
	{/each}
	{#if result.count > result.passages.length}
		<li>
			<a href={readerLink(result.id, query)} class="inline-flex min-h-11 items-center font-semibold underline">
				{$_('home.search.allPlaces', { values: { count: result.count } })}
			</a>
		</li>
	{/if}
</ul>
