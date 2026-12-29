<script>
	import { onDestroy, onMount, tick } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import {
		buildChanges,
		findPlaces,
		placeInTurns,
		passageOfPlace,
		placesInSegments,
		revertChanges
	} from '$lib/corrections';
	import {
		checkTermSuggestions,
		deleteTerm,
		getGlossary,
		getTermSuggestions,
		ignoreWord,
		isCommon,
		learnTerm,
		saveSegmentTexts,
		saveTerm,
		unignoreWord
	} from '$lib/glossary';
	import { isWaitingForAudio } from '$lib/resilientMedia';
	import { currentTranscription } from '$lib/stores';
	import Button from './ui/Button.svelte';
	import IconButton from './ui/IconButton.svelte';
	import Spinner from './ui/Spinner.svelte';
	import CorrectionCard from './CorrectionCard.svelte';
	import { BookA, ChevronDown, ChevronUp, X } from 'lucide-svelte';

	// The words to correct, as cards beside their passages like comments in Word. On
	// narrow screens only the open one is shown, at the bottom.
	export let turns;
	export let open = false;
	export let beside = true; // there is room for a bar next to the text
	export let textColumn = null; // the element with the text, to align the cards with
	export let turnsShown = 0; // turns further down are not rendered yet
	export let top = 0; // height of what covers the top of the page
	export let bottom = 0; // and the bottom
	export let onListen; // (from, to) => void, plays a stretch of the recording
	export let onPause; // () => void
	export let paused = true; // whether the recording is currently paused
	export let mediaStatus = null; // see resilientMedia
	export let onReveal; // (turn, key) => void, scrolls to a word
	export let items = []; // out: the words, for marking them in the text
	export let activeKey = null; // out: the open one
	export let count = 0; // out: suggestions that are still open

	const POLL_INTERVAL = 3000;
	const GAP = 8; // pixels between two cards
	const MAX_REMEMBERED = 4; // words; anything longer is rewording, not a term

	let enabled = false;
	let running = false;
	let error = '';
	let suggestions = [];
	let manual = null; // the words the user selected
	let draft = null; // of the open card
	let showOrdinary = false;
	let busy = false;
	let terms = [];
	let notice = null; // {text, undo}
	let noticeTimer;
	let timer;
	let destroyed = false;

	$: id = $currentTranscription.id;
	$: segments = $currentTranscription.result?.segments ?? [];
	$: likely = suggestions.filter((s) => s.kind !== 'ordinary');
	$: ordinaryCount = suggestions.length - likely.length;
	$: items = buildItems(showOrdinary ? suggestions : likely, manual, segments, turns);
	$: count = likely.length;
	$: active = items.find((item) => item.key === activeKey) ?? null;
	$: if (activeKey && !active) close();
	$: position = active ? items.indexOf(active) : -1;

	function buildItems(list, selected, segments, turns) {
		const result = [];
		const add = (item, first) => {
			const at = first && placeInTurns(turns, first);
			if (at)
				result.push({ ...item, ...at, passage: passageOfPlace(segments[first.index], first) });
		};
		if (selected) add(selected, selected.pieces[0]);
		for (const s of list) {
			let heard = s.heard;
			let places = findPlaces(segments, heard);
			if (!places.length) places = findPlaces(segments, (heard = s.word));
			add(
				{
					key: `word:${s.word}`,
					word: s.word,
					heard,
					correct: s.correct,
					places,
					canRemember: true
				},
				places[0]
			);
		}
		return result.sort((a, b) => a.turn - b.turn || a.start - b.start);
	}

	onMount(refresh);
	onDestroy(() => {
		destroyed = true;
		clearTimeout(timer);
		clearTimeout(noticeTimer);
		clearTimeout(scrollTimer);
		observer?.disconnect();
	});

	async function refresh() {
		clearTimeout(timer);
		try {
			const state = await getTermSuggestions(id);
			if (destroyed) return;
			({ enabled, running, error, suggestions } = state);
			await tick();
			// The spelling may only have arrived now. What the user typed is kept.
			if (draft && !draft.typed && active?.correct) draft = { ...draft, text: active.correct };
		} catch (err) {
			console.warn('Could not load the suggested terms:', err);
			if (running) error = err.message;
			running = false;
		}
		if (running && !destroyed) timer = setTimeout(refresh, POLL_INTERVAL);
	}

	const loadTerms = async () => (terms = await getGlossary());

	let wasOpen = false;
	$: if (open !== wasOpen) {
		wasOpen = open;
		if (open) {
			loadTerms().catch((err) => console.warn('Could not load the glossary:', err));
			if (!error) check();
		} else {
			close();
			showNotice(null);
		}
	}

	// Asks the language model about the words it has not seen yet.
	async function check() {
		if (!enabled || running || !suggestions.some((s) => !s.kind)) return;
		error = '';
		running = true;
		try {
			await checkTermSuggestions(id);
			timer = setTimeout(refresh, POLL_INTERVAL);
		} catch (err) {
			running = false;
			error = err.message;
		}
	}

	export function openItem(key, scrolling = false) {
		const item = items.find((i) => i.key === key);
		if (!item || key === activeKey) return;
		if (key !== 'manual') manual = null;
		activeKey = key;
		draft = {
			text: item.correct || item.heard,
			typed: false,
			all: key !== 'manual',
			remember: item.canRemember && !item.common && !item.wasCorrected
		};
		clearTimeout(scrollTimer);
		scrollTimer = setTimeout(uncover, scrolling ? 700 : 250);
	}

	// Scrolls an open card out from behind the player, once it has its place and size.
	let scrollTimer;
	function uncover() {
		const card = beside && column?.querySelector(`[data-card="${CSS.escape(activeKey ?? '')}"]`);
		if (!card) return;
		const hidden = card.getBoundingClientRect().bottom + GAP - (window.innerHeight - bottom);
		if (hidden > 0) window.scrollBy({ top: hidden, behavior: 'smooth' });
	}

	function close() {
		activeKey = null;
		draft = null;
		manual = null;
	}

	// Opens a card for words selected in the text of a turn.
	export async function correct(turnIndex, start, end) {
		const turn = turns[turnIndex];
		const heard = turn.text.slice(start, end);
		const known = items.find(
			(i) => i.word && i.turn === turnIndex && i.start === start && i.end === end
		);
		open = true;
		await tick();
		if (known) {
			openItem(known.key);
			return;
		}
		const pieces = placesInSegments(turn, start, end);
		const canRemember = heard.split(/\s+/).length <= MAX_REMEMBERED;
		let common = true;
		if (canRemember) {
			try {
				common = await isCommon(id, heard);
			} catch (err) {
				console.warn('Could not look up the word:', err);
			}
		}
		if (destroyed) return;
		close();
		manual = {
			key: 'manual',
			heard,
			pieces,
			places: pieces.length === 1 ? findPlaces(segments, heard) : pieces.slice(0, 1),
			canRemember,
			common,
			wasCorrected: turn.corrections.some((c) => c.start < end && c.end > start)
		};
		await tick();
		openItem('manual');
	}

	// The button mirrors the player: the word being heard shows pause, and starts over
	// when it is played again.
	let listening = null; // key of the word played last
	function listen(item) {
		if (listening === item.key && !paused) {
			onPause();
			return;
		}
		listening = item.key;
		onListen(item.passage.from, item.passage.to);
	}

	function showNotice(value) {
		clearTimeout(noticeTimer);
		notice = value;
		if (value) noticeTimer = setTimeout(() => (notice = null), 15000);
	}

	async function run(action) {
		if (busy) return;
		busy = true;
		try {
			await action();
		} catch (err) {
			console.error('Correction error:', err);
			const { code, value = '', term = '' } = err.problem ?? {};
			let message = $_('reader.corrector.saveFailed');
			if (code) message = $_(`glossary.problems.${code}`, { values: { value, term } });
			else if (err.status === 409) message = $_('reader.corrector.changed');
			toast.error(message, { duration: 6000 });
		} finally {
			busy = false;
		}
	}

	async function change(changes) {
		if (changes.length) $currentTranscription = await saveSegmentTexts(id, changes);
	}

	// Takes back what learnTerm did to the glossary.
	async function forget(saved, before) {
		const old = before.find((term) => term.id === saved.id);
		await (old ? saveTerm(old) : deleteTerm(saved.id));
	}

	const save = () =>
		run(async () => {
			const item = active;
			const to = draft.text.trim().replace(/\s+/g, ' ');
			const remember = draft.remember && item.canRemember;
			let places;
			if (to === item.heard) places = [];
			else if (draft.all && item.places.length > 1) places = item.places.map((p) => ({ ...p, to }));
			else if (item.pieces) places = item.pieces.map((p, i) => ({ ...p, to: i ? '' : to }));
			else places = [{ ...item.places[0], to }];

			const before = segments;
			const changes = buildChanges(before, places);
			// The glossary first: it can refuse the term, and then nothing has changed.
			let learned = null;
			let known = [];
			if (remember) {
				known = await loadTerms();
				learned = await learnTerm(item.heard, to);
			}
			try {
				await change(changes);
			} catch (err) {
				if (learned) await forget(learned, known);
				throw err;
			}
			close();
			showNotice({
				text: [
					changes.length && $_('reader.corrector.saved', { values: { count: places.length } }),
					learned && $_('reader.corrector.remembered', { values: { term: learned.term } })
				]
					.filter(Boolean)
					.join(' '),
				undo: async () => {
					await change(revertChanges(before, changes));
					if (learned) await forget(learned, known);
				}
			});
			refreshSoon();
		});

	const ignore = (item) =>
		run(async () => {
			await ignoreWord(item.word);
			if (activeKey === item.key) close();
			suggestions = suggestions.filter((s) => s.word !== item.word);
			showNotice({
				text: $_('reader.corrector.ignored', { values: { word: item.word } }),
				undo: () => unignoreWord(item.word)
			});
		});

	const undo = () =>
		run(async () => {
			await notice.undo();
			showNotice(null);
			refreshSoon();
		});

	// While the model works, the next poll brings the news anyway.
	function refreshSoon() {
		if (!running) refresh();
	}

	function step(delta) {
		if (!items.length) return;
		let next = position + delta;
		if (position < 0) {
			// From the first word below the top of the page
			const marks = items.map((i) => anchorOf(i.key)?.getBoundingClientRect().top);
			next = marks.findIndex((y) => y !== undefined && y > top);
			if (next < 0) next = 0;
			else if (delta < 0) next -= 1;
		}
		const item = items[(next + items.length) % items.length];
		openItem(item.key, true);
		onReveal(item.turn, item.key);
	}

	// --- Placing the cards ----------------------------------------------------
	let column;
	let headHeight = 0;
	let anchors = {}; // where the marked words are, in pixels from the top of the bar
	let heights = {};
	let observer;

	const anchorOf = (key) => textColumn?.querySelector(`[data-anchor="${CSS.escape(key)}"]`);

	async function measure() {
		await tick();
		if (!column || !textColumn) return;
		const origin = column.getBoundingClientRect().top;
		const found = {};
		for (const { key } of items) {
			const mark = anchorOf(key);
			if (mark) found[key] = mark.getBoundingClientRect().top - origin;
		}
		anchors = found;
	}

	$: if (open && beside && textColumn && column) {
		observer?.disconnect();
		observer = new ResizeObserver(measure);
		observer.observe(textColumn);
	}
	$: items, turnsShown, open, beside, measure();

	// Each card is level with its word, or below the previous card if that is in the way.
	$: layout = place(items, anchors, heights, headHeight);
	function place(items, anchors, heights, head) {
		const tops = {};
		let free = head + GAP;
		for (const { key } of items) {
			if (anchors[key] === undefined) continue;
			tops[key] = Math.max(anchors[key] - GAP, free);
			free = tops[key] + (heights[key] ?? 90) + GAP;
		}
		return { tops, height: free };
	}
</script>

<datalist id="glossary-terms">
	{#each terms as { term }}<option value={term} />{/each}
</datalist>

{#if open}
	<aside
		data-correction-bar
		bind:this={column}
		aria-label={$_('reader.corrector.title')}
		class={beside
			? 'relative'
			: 'fixed inset-x-0 z-20 max-h-[60vh] overflow-y-auto border-t border-border bg-background px-4 pb-3 shadow-2xl'}
		style={beside ? `min-height: ${layout.height + bottom}px` : `bottom: ${bottom}px`}
	>
		<div
			bind:offsetHeight={headHeight}
			class="sticky z-[5] bg-background pb-2 text-[0.8rem] {beside ? 'pt-5' : 'pt-3'}"
			style="top: {beside ? top : 0}px"
		>
			<div class="flex items-center gap-1.5">
				<h2 class="flex flex-1 items-center gap-2 text-[0.88rem] font-semibold text-foreground">
					<BookA size={15} class="text-primary" />
					{$_('reader.corrector.title')}
					{#if items.length}
						<span class="font-normal text-muted-foreground tabular-nums">
							{position >= 0 ? `${position + 1} / ` : ''}{items.length}
						</span>
					{/if}
				</h2>
				<IconButton
					size="sm"
					title={$_('reader.corrector.previous')}
					disabled={!items.length}
					on:click={() => step(-1)}><ChevronUp size={14} /></IconButton
				>
				<IconButton
					size="sm"
					title={$_('reader.corrector.next')}
					disabled={!items.length}
					on:click={() => step(1)}><ChevronDown size={14} /></IconButton
				>
				<IconButton size="sm" title={$_('reader.corrector.hide')} on:click={() => (open = false)}>
					<X size={14} />
				</IconButton>
			</div>

			{#if notice}
				<p class="mt-2 text-foreground" role="status">
					{notice.text}
					<button
						type="button"
						class="font-semibold text-primary hover:underline"
						disabled={busy}
						on:click={undo}>{$_('reader.corrector.undo')}</button
					>
				</p>
			{:else if !active}
				<p class="mt-2 text-muted-foreground">{$_('reader.corrector.hint')}</p>
			{/if}
			{#if running}
				<p class="mt-2 flex items-center gap-2 text-muted-foreground" data-checking>
					<Spinner size={14} />
					{$_('reader.corrector.running')}
				</p>
			{:else if error}
				<p class="mt-2 text-red-400" role="alert">{$_('reader.corrector.failed')}: {error}</p>
				<Button size="sm" variant="secondary" class="mt-2" on:click={check}
					>{$_('reader.corrector.retry')}</Button
				>
			{/if}
			{#if ordinaryCount}
				<button
					type="button"
					class="mt-1 text-primary hover:underline"
					on:click={() => (showOrdinary = !showOrdinary)}
				>
					{showOrdinary
						? $_('reader.corrector.hideOrdinary')
						: $_('reader.corrector.showOrdinary', { values: { count: ordinaryCount } })}
				</button>
			{/if}
		</div>

		{#each beside ? items : active ? [active] : [] as item (item.key)}
			<div
				data-card={item.key}
				bind:offsetHeight={heights[item.key]}
				class={beside ? 'absolute inset-x-0 transition-[top] duration-150' : ''}
				class:invisible={beside && layout.tops[item.key] === undefined}
				style={beside ? `top: ${layout.tops[item.key] ?? 0}px` : ''}
			>
				{#if item.key === activeKey}
					<CorrectionCard
						{item}
						bind:draft
						{busy}
						onClose={close}
						onSave={save}
						onIgnore={() => ignore(item)}
						onListen={() => listen(item)}
						playing={listening === item.key && !paused}
						waiting={listening === item.key && isWaitingForAudio(mediaStatus)}
					/>
				{:else}
					<CorrectionCard
						{item}
						{busy}
						onOpen={() => openItem(item.key)}
						onIgnore={() => ignore(item)}
						onListen={() => listen(item)}
						playing={listening === item.key && !paused}
						waiting={listening === item.key && isWaitingForAudio(mediaStatus)}
					/>
				{/if}
			</div>
		{/each}
	</aside>
{/if}
