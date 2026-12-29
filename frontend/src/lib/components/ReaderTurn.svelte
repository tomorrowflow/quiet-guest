<script>
	import { formatPosition } from '$lib/dates';
	import { findHits } from '$lib/search';
	import { onDestroy } from 'svelte';
	import { _ } from 'svelte-i18n';
	import { ArrowLeftRight, Pencil } from 'lucide-svelte';
	import IconButton from './ui/IconButton.svelte';

	// One turn of the conversation: everything a speaker said before the next
	// person took over. Read-only by design — no timing inputs, no per-segment
	// statistics, nothing to edit.
	export let turn;
	export let terms = []; // what is searched for, if this turn has all of it
	export let focused = false; // the search match currently being stepped through
	export let playing = false; // the turn the media is currently inside
	export let onSeek = null;
	export let onRename = null; // (label) => void, opens the speaker names dialog
	export let onCorrect = null; // (turn) => void, opens the speaker correction dialog
	export let anchors = []; // words with a card in the correction bar: [{start, end, key}]
	export let activeAnchor = null; // the key of the open one
	export let onAnchor = null; // (key) => void

	// The whole paragraph jumps the player to it, except when the click ends a text
	// selection (copying a quote) or lands on one of the paragraph's own buttons.
	function onParagraphClick(e) {
		clearTimeout(seekTimer);
		if (!onSeek || e.target.closest('button, [data-anchor]')) return;
		if (window.getSelection()?.toString()) return;
		// A double click selects a word: its first click must not move the player.
		if (e.target.closest('[data-turn-text]')) seekTimer = setTimeout(() => onSeek(turn.start), 250);
		else onSeek(turn.start);
	}
	let seekTimer;
	onDestroy(() => clearTimeout(seekTimer));
	$: parts = splitText(turn.text, terms, turn.corrections, anchors);

	// Splits the text around every occurrence of the search terms, every corrected term and every
	// word in the correction bar, so all can be marked up without handing raw transcript text to the DOM as HTML.
	function splitText(text, terms, corrections, anchors) {
		const hits = findHits(text, terms);
		const cuts = new Set([0, text.length]);
		for (const { start, end } of [...hits, ...corrections, ...anchors]) cuts.add(start).add(end);
		const edges = [...cuts].sort((a, b) => a - b);
		const covering = (ranges, at) => ranges.find((r) => r.start <= at && at < r.end);
		return edges.slice(0, -1).map((start, i) => ({
			start,
			text: text.slice(start, edges[i + 1]),
			anchor: covering(anchors, start)?.key,
			hit: !!covering(hits, start),
			from: covering(corrections, start)?.from
		}));
	}
</script>

<!-- Mouse convenience only: the header button below is the keyboard-accessible way
     to jump here, so the container needs no role or key handler of its own. -->
<!-- svelte-ignore a11y-click-events-have-key-events a11y-no-static-element-interactions -->
<div
	data-reader-turn
	data-start={turn.start}
	on:click={onParagraphClick}
	class="group grid cursor-pointer grid-cols-[4rem_minmax(0,1fr)] gap-x-3 rounded-lg px-2.5 py-2.5 transition-colors {playing
		? 'bg-hit'
		: 'hover:bg-background'} {focused ? 'outline outline-2 outline-edge' : ''}"
>
	<button
		type="button"
		class="self-start text-left tabular-nums text-live underline underline-offset-4"
		title={$_('reader.seekHere')}
		on:click={() => onSeek && onSeek(turn.start)}>{formatPosition(turn.start)}</button
	>
	<div class="min-w-0">
	{#if turn.speaker}
		<div class="flex items-center gap-1">
			<span class="font-semibold">{turn.speaker}</span>
			<span
				class="-my-1.5 flex opacity-0 transition-opacity focus-within:opacity-100 group-hover:opacity-100 [@media(hover:none)]:opacity-100"
			>
				{#if onRename}
					<IconButton
						size="sm"
						title={$_('reader.renameSpeaker', { values: { name: turn.speaker } })}
						on:click={() => onRename(turn.label)}><Pencil size={14} /></IconButton
					>
				{/if}
				{#if onCorrect}
					<IconButton size="sm" title={$_('reader.correctSpeaker')} on:click={() => onCorrect(turn)}
						><ArrowLeftRight size={14} /></IconButton
					>
				{/if}
			</span>
		</div>
	{/if}

	<!-- data-at is where each piece starts in the text, for finding what was selected -->
	<p data-turn-text class="leading-relaxed">
		{#each parts as part}
			{#if part.anchor}
				<span
					data-at={part.start}
					data-anchor={part.anchor}
					role="button"
					tabindex="0"
					class="cursor-pointer rounded text-foreground transition-colors {part.anchor === activeAnchor
						? 'bg-mark outline outline-2 outline-foreground'
						: 'bg-mark hover:underline'}"
					on:click={() => onAnchor?.(part.anchor)}
					on:keydown={(e) => {
						if (e.key !== 'Enter' && e.key !== ' ') return;
						e.preventDefault();
						onAnchor?.(part.anchor);
					}}>{part.text}</span
				>
			{:else if part.hit || part.from}
				<mark
					data-at={part.start}
					data-hit={part.hit || undefined}
					class="text-foreground {part.hit ? 'rounded bg-hit outline outline-1 outline-live' : 'bg-transparent'} {part.from
						? 'cursor-help underline decoration-muted-foreground decoration-dotted underline-offset-4'
						: 'px-0.5'}"
					title={part.from ? $_('reader.corrected', { values: { from: part.from } }) : undefined}
					>{part.text}</mark
				>
			{:else}
				<span data-at={part.start}>{part.text}</span>
			{/if}
		{/each}
	</p>
	</div>
</div>
