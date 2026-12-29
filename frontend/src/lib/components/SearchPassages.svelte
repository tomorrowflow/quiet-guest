<script>
	import { ArrowRight } from 'lucide-svelte';
	import { _ } from 'svelte-i18n';
	import { markHits, readerLink } from '$lib/search';
	import { formatClockTime, speakerPalette } from '$lib/utils';

	// Where a search was found in one transcript, below its row on the home page.
	export let result; // {id, count, passages}, see searchTranscripts
	export let query;
	export let terms;
</script>

<ul class="ml-6 space-y-0.5 border-l border-border pl-3 sm:ml-9">
	{#each result.passages as passage}
		<li>
			<a
				href={readerLink(result.id, query, passage.start)}
				class="block rounded-lg px-3 py-2 transition-colors hover:bg-muted/60"
			>
				<span class="flex items-baseline gap-2.5">
					{#if passage.speaker}
						<span class="text-[0.75rem] font-semibold {speakerPalette(passage.label)?.text ?? ''}">
							{passage.speaker}
						</span>
					{/if}
					<span class="text-[0.7rem] font-mono text-muted-foreground tabular-nums">
						{formatClockTime(passage.start)}
					</span>
				</span>
				<span class="mt-0.5 block text-[0.85rem] leading-6 text-foreground/90">
					{#each markHits(passage.text, terms) as piece}{#if piece.hit}<mark
								class="rounded bg-amber-400/30 text-foreground">{piece.text}</mark
							>{:else}{piece.text}{/if}{/each}
				</span>
			</a>
		</li>
	{/each}
	{#if result.count > result.passages.length}
		<li>
			<a
				href={readerLink(result.id, query)}
				class="inline-flex items-center gap-1 rounded-lg px-3 py-1.5 text-[0.78rem] font-medium text-primary hover:underline"
			>
				{$_('home.search.allPlaces', { values: { count: result.count } })}
				<ArrowRight size={12} />
			</a>
		</li>
	{/if}
</ul>
