<script>
	import { onDestroy, onMount, tick } from 'svelte';
	import { browser } from '$app/environment';
	import { page } from '$app/stores';
	import { _, locale } from 'svelte-i18n';
	import { currentTranscription, currentVideoPlayerTime } from '$lib/stores';
	import { buildSpeakerTurns, CLIENT_API_HOST } from '$lib/utils';
	import { placeInTurns, wholeWords } from '$lib/corrections';
	import { containsAll, fold, searchTerms } from '$lib/search';
	import { isWaitingForAudio, resilientMedia } from '$lib/resilientMedia';
	import { getLanguageLabel } from '$lib/languages';
	import { STATUS } from '$lib/recordings';
	import { whenVisible } from '$lib/whenVisible';
	import DetailHeader from './DetailHeader.svelte';
	import PlayerBar from './PlayerBar.svelte';
	import ReaderTurn from './ReaderTurn.svelte';
	import SummaryPanel from './SummaryPanel.svelte';
	import CorrectionBar from './CorrectionBar.svelte';
	import ModalSpeakerNames from './ModalSpeakerNames.svelte';
	import ModalSegmentSpeakers from './ModalSegmentSpeakers.svelte';
	import Chips from './ui/Chips.svelte';
	import IconButton from './ui/IconButton.svelte';
	import SearchField from './ui/SearchField.svelte';
	import Select from './ui/Select.svelte';
	import Spinner from './ui/Spinner.svelte';
	import { ChevronDown, ChevronUp, LocateFixed } from 'lucide-svelte';

	const TURNS_PER_PAGE = 30;
	const SEEK_TOLERANCE = 0.1; // seconds; matches the editor's player

	let language = 'original';
	let turnsToShow = TURNS_PER_PAGE;
	// Set when coming from the search or the tasks: what was searched for, and the time
	// of the passage that was picked.
	const params = $page.url.searchParams;
	const openAt = params.has('t') ? Number(params.get('t')) : NaN;
	let query = params.get('q') ?? '';
	let matchCursor = 0;
	let speakersOpen = false;
	let speakerFocus = null;
	let correctOpen = false;
	let correctIndices = [];

	// The conversation is read as turns, not as subtitle cues — the same grouping the
	// speaker transcript download produces, so the page and the file always agree.
	$: segments =
		language === 'original'
			? $currentTranscription?.result?.segments ?? []
			: $currentTranscription?.translations?.find((t) => t.targetLanguage === language)?.result
					?.segments ?? [];
	$: turns = buildSpeakerTurns(segments, $currentTranscription?.speakerNames);
	$: speakers = turns.some((turn) => turn.speaker);

	// --- Search -------------------------------------------------------------
	// Two characters is enough here: unlike the search across all recordings this
	// runs over already-loaded text, so there is nothing to debounce.
	$: terms = searchTerms(query);
	$: foldedTurns = turns.map((turn) => fold(turn.text));
	$: matches = foldedTurns.flatMap((text, i) => (containsAll(text, terms) ? [i] : []));
	$: matching = new Set(matches);
	$: focusedTurn = matches.length ? matches[Math.min(matchCursor, matches.length - 1)] : -1;

	let lastTerms = '';
	$: if (terms.join('\n') !== lastTerms) {
		lastTerms = terms.join('\n');
		matchCursor = 0;
	}

	// Matches are found across every turn, including ones the window has not rendered
	// yet, so the focused one has to be pulled in or there would be nothing to scroll to.
	$: if (focusedTurn >= turnsToShow) turnsToShow = focusedTurn + 10;

	// Find-in-page behaviour: move to the hit as the query is typed rather than waiting
	// for the next/previous buttons, debounced so the page does not chase every keystroke.
	let revealTimer;
	$: scheduleReveal(matches);

	function scheduleReveal(hits) {
		if (!browser) return;
		clearTimeout(revealTimer);
		if (!hits.length) return;
		revealTimer = setTimeout(() => scrollToMatch(hits[Math.min(matchCursor, hits.length - 1)]), 250);
	}

	function stepMatch(delta) {
		if (!matches.length) return;
		clearTimeout(revealTimer); // a deliberate step wins over a pending reveal
		matchCursor = (matchCursor + delta + matches.length) % matches.length;
		scrollToMatch(matches[matchCursor]);
	}

	// Long paragraphs do not fit on the screen, so this goes to the word in them.
	async function scrollToMatch(index, from = 0) {
		if (index >= turnsToShow) turnsToShow = index + 10;
		await tick();
		const row = document.querySelectorAll('[data-reader-turn]')[index];
		const hits = [...(row?.querySelectorAll('[data-hit]') ?? [])];
		const hit = hits.find((mark) => Number(mark.dataset.at) >= from) ?? hits[0] ?? row;
		hit?.scrollIntoView({ behavior: 'smooth', block: 'center' });
	}

	// Opens the passage that was picked elsewhere, with the player ready there.
	onMount(() => {
		if (params.has('names') && speakers) openSpeakers();
		if (Number.isNaN(openAt) || !turns.length) return;
		clearTimeout(revealTimer);
		const hasStart = (i) => turns[i].parts.some((p) => segments[p.index].start === openAt);
		const index = matches.find(hasStart) ?? turnIndexAt(openAt);
		seekTo(openAt);
		if (!matching.has(index)) {
			scrollToTurn(index);
			return;
		}
		matchCursor = matches.indexOf(index);
		const part = turns[index].parts.find((p) => segments[p.index].start >= openAt);
		scrollToMatch(index, part?.start);
	});

	function onSearchKeydown(e) {
		if (e.key !== 'Enter') return;
		e.preventDefault();
		stepMatch(e.shiftKey ? -1 : 1);
	}

	// --- Navigation ---------------------------------------------------------
	// Turns past the rendered window have no row to scroll to yet, so grow the window
	// first and wait for Svelte to flush before looking the row up.
	async function scrollToTurn(index, behavior = 'smooth') {
		if (index < 0 || index >= turns.length) return;
		if (index >= turnsToShow) turnsToShow = index + 10;
		await tick();
		const rows = document.querySelectorAll('[data-reader-turn]');
		rows[index]?.scrollIntoView({ behavior, block: 'center' });
	}

	function turnIndexAt(time) {
		const idx = turns.findIndex((turn, i) => {
			const next = turns[i + 1];
			return time >= turn.start && (!next || time < next.start);
		});
		if (idx !== -1) return idx;
		if (!turns.length) return -1;
		return time < turns[0].start ? 0 : turns.length - 1;
	}

	function goToPlayingTurn() {
		scrollToTurn(turnIndexAt($currentVideoPlayerTime));
	}

	// --- Player -------------------------------------------------------------
	let media;
	let canPlay = false;
	let paused = true;
	// Set once the user has played or positioned the media; until then the time is 0
	// and highlighting would light up the first paragraph of every transcript.
	let engaged = false;
	// While only a short passage is played: {from, to} in seconds. The slider then marks
	// where it is in the recording, instead of following it.
	let passage = null;
	$: shownTime = passage?.from ?? $currentVideoPlayerTime;
	let duration = 0;
	let mediaError = '';
	// True while the source is being swapped; the element's time reads 0 meanwhile.
	let reloading = false;
	let mediaStatus = null;

	// Which turn the playhead currently sits in, highlighted once the user engaged.
	$: playingTurn = engaged ? turnIndexAt($currentVideoPlayerTime) : -1;

	$: mediaSrc = $currentTranscription
		? `${CLIENT_API_HOST}/api/video/${encodeURIComponent($currentTranscription.fileName)}`
		: '';

	function handleMediaError() {
		console.error('Media element error:', media?.error);
		mediaError = $_('reader.mediaError');
		canPlay = false;
	}

	// play() returns a promise that rejects when the source never loaded; without a
	// catch that surfaces as an unhandled rejection on every click.
	function togglePlay() {
		if (!media) return;
		passage = null;
		if (!media.paused) {
			media.pause();
			return;
		}
		const played = media.play();
		if (played && typeof played.catch === 'function') {
			// A source that failed to load is retried by resilientMedia, which resumes
			// playback once it is back; only its `fatalerror` is shown to the user.
			played.catch((err) => {
				console.warn('Audio playback deferred:', err);
			});
		}
	}

	$: if (canPlay && !reloading && media && Math.abs(media.currentTime - $currentVideoPlayerTime) > SEEK_TOLERANCE) {
		media.currentTime = $currentVideoPlayerTime;
	}

	function seekTo(time) {
		engaged = true;
		passage = null;
		$currentVideoPlayerTime = time;
	}

	// Jumps to where a summary point was said: the player and the page together.
	function jumpTo(time) {
		seekTo(time);
		scrollToTurn(turnIndexAt(time));
	}

	// The player moves the reading position along with the audio. Scrolling is instant
	// and once per frame: smooth scrolls would pile up while the slider is dragged.
	let scrollFrame;
	function seekFromPlayer(time) {
		seekTo(time);
		cancelAnimationFrame(scrollFrame);
		scrollFrame = requestAnimationFrame(() => scrollToTurn(turnIndexAt(time), 'auto'));
	}

	// Plays a voice sample from the speakers dialog, so a speaker can be recognised
	// by ear before naming them.
	function listenAt(time) {
		seekTo(time);
		if (media) media.currentTime = time;
		if (media?.paused) togglePlay();
	}

	// --- Correcting words -----------------------------------------------------
	const ROOM_BESIDE = '(min-width: 1100px)'; // two columns, see the markup

	let bar;
	let barOpen = false;
	let beside = true;
	let barItems = [];
	let activeKey = null;
	let suggestionCount = 0;
	let textColumn;
	let searchHeight = 0; // of what stays at the top of the transcript
	let playerHeight = 0;
	let selected = null; // {turn, start, end, x, y}: words selected in the text

	$: original = language === 'original';
	$: tabs = [
		{ value: false, label: $_('reader.summary.title') },
		...(original
			? [
					{
						value: true,
						label: [$_('reader.corrector.title'), suggestionCount || ''].join(' ').trim()
					}
			  ]
			: [])
	];
	$: if (!original) barOpen = false;
	$: anchors = barOpen && original ? anchorsByTurn(barItems, activeKey, turns) : new Map();

	// The first place of every word in the bar, and all places of the open one.
	function anchorsByTurn(items, active, turns) {
		const byTurn = new Map();
		const add = (at, key) => at && byTurn.set(at.turn, [...(byTurn.get(at.turn) ?? []), { ...at, key }]);
		for (const item of [...items].sort((a, b) => (b.key === active) - (a.key === active))) {
			add(item, item.key);
			if (item.key !== active) continue;
			for (const place of item.pieces?.slice(1) ?? item.places.slice(1)) {
				add(placeInTurns(turns, place), item.key);
			}
		}
		return byTurn;
	}

	// Where a point of the selection is in the text of its turn.
	function positionInText(node, offset) {
		const piece = (node.nodeType === Node.TEXT_NODE ? node.parentElement : node)?.closest('[data-at]');
		return piece && node.nodeType === Node.TEXT_NODE ? Number(piece.dataset.at) + offset : null;
	}

	function onSelectionChange() {
		selected = null;
		const selection = window.getSelection();
		if (!original || !selection?.rangeCount || selection.isCollapsed) return;
		const range = selection.getRangeAt(0);
		const paragraph = (
			range.startContainer.nodeType === Node.TEXT_NODE
				? range.startContainer.parentElement
				: range.startContainer
		)?.closest('[data-turn-text]');
		const row = paragraph?.closest('[data-reader-turn]');
		if (!row || !textColumn?.contains(row)) return;
		const turn = [...document.querySelectorAll('[data-reader-turn]')].indexOf(row);
		const text = turns[turn]?.text ?? '';
		const start = positionInText(range.startContainer, range.startOffset);
		if (start === null) return;
		// A triple click ends the selection in the next paragraph.
		const end = paragraph.contains(range.endContainer)
			? positionInText(range.endContainer, range.endOffset) ?? text.length
			: text.length;
		const words = wholeWords(text, start, end);
		if (!words) return;
		const box = [...range.getClientRects()].filter((r) => r.width > 1);
		const last = box[box.length - 1] ?? range.getBoundingClientRect();
		selected = { turn, ...words, x: Math.min(last.right, window.innerWidth - 120), y: last.bottom + 6 };
	}

	function correctSelected() {
		const { turn, start, end } = selected;
		selected = null;
		window.getSelection()?.removeAllRanges();
		bar.correct(turn, start, end);
	}

	async function revealWord(turn, key) {
		if (turn >= turnsToShow) turnsToShow = turn + 10;
		await tick();
		const mark = textColumn?.querySelector(`[data-anchor="${CSS.escape(key)}"]`);
		if (mark) mark.scrollIntoView({ behavior: 'smooth', block: 'center' });
		else scrollToTurn(turn);
	}

	onMount(() => {
		const room = window.matchMedia(ROOM_BESIDE);
		const update = () => (beside = room.matches);
		update();
		room.addEventListener('change', update);
		return () => room.removeEventListener('change', update);
	});

	// Plays only a word, to hear what was really said.
	function listenTo(from, to) {
		listenAt(from);
		passage = { from, to };
	}

	// Leaves the player at the passage, so that it can be played on from there.
	function stopListening() {
		media?.pause();
		if (passage) seekTo(passage.from);
	}

	function onTimeUpdate(time) {
		if (reloading) return;
		$currentVideoPlayerTime = time;
		if (passage && time >= passage.to) stopListening();
	}

	function openCorrection(turn) {
		correctIndices = turn.indices;
		correctOpen = true;
	}

	function openSpeakers(label = null) {
		speakerFocus = label;
		speakersOpen = true;
	}

	let summaryPanel;
	let canRepeat = false;

	onDestroy(() => {
		clearTimeout(revealTimer);
		if (browser) cancelAnimationFrame(scrollFrame);
	});
</script>

<ModalSpeakerNames
	bind:open={speakersOpen}
	tr={$currentTranscription}
	focusLabel={speakerFocus}
	onListen={listenAt}
	onTogglePlay={togglePlay}
	{paused}
	{mediaStatus}
	onSaved={(updated) => currentTranscription.set(updated)}
/>
<ModalSegmentSpeakers
	bind:open={correctOpen}
	tr={$currentTranscription}
	{segments}
	indices={correctIndices}
	onListen={listenAt}
	onTogglePlay={togglePlay}
	{paused}
	{mediaStatus}
	onSaved={(updated) => currentTranscription.set(updated)}
/>

<svelte:document on:selectionchange={onSelectionChange} />
<svelte:window on:scroll={() => (selected = null)} />

{#if selected}
	<!-- Without preventDefault the click would clear the selection first. -->
	<button
		type="button"
		data-correct-selection
		class="fixed z-30 min-h-11 rounded-lg bg-primary px-3.5 text-[0.9375rem] font-semibold text-primary-foreground shadow-lg"
		style="left: {selected.x}px; top: {selected.y}px"
		on:mousedown|preventDefault
		on:click={correctSelected}
	>
		{$_('reader.corrector.correct')}
	</button>
{/if}

<div class="max-w-6xl space-y-6" style="padding-bottom: {playerHeight + 24}px">
	<DetailHeader
		tr={$currentTranscription}
		onSpeakers={() => openSpeakers()}
		onSummary={canRepeat ? () => summaryPanel.create() : null}
	/>

	{#if $currentTranscription.status < STATUS.done}
		<p class="flex items-center gap-3 py-12 text-muted-foreground" role="status">
			{#if $currentTranscription.status >= 0}<Spinner size={22} />{/if}
			{$_($currentTranscription.status < 0 ? 'recordings.state.failed' : 'reader.waiting')}
		</p>
	{:else}
		<div class="grid gap-x-10 gap-y-6 min-[1100px]:grid-cols-[minmax(0,5fr)_minmax(0,6fr)]">
			<div class="flex min-w-0 flex-col gap-5">
				<div>
					<Chips joined label={$_('reader.view')} bind:value={barOpen} options={tabs} />
				</div>
				<div class:hidden={barOpen && beside}>
					<SummaryPanel
						bind:this={summaryPanel}
						bind:canRepeat
						onSeek={jumpTo}
						onNameSpeakers={() => openSpeakers()}
					/>
				</div>
				{#if original}
					<CorrectionBar
						bind:this={bar}
						bind:open={barOpen}
						bind:items={barItems}
						bind:activeKey
						bind:count={suggestionCount}
						{turns}
						{beside}
						{textColumn}
						turnsShown={turnsToShow}
						top={searchHeight}
						bottom={playerHeight}
						onListen={listenTo}
						onPause={stopListening}
						{paused}
						{mediaStatus}
						onReveal={revealWord}
					/>
				{/if}
			</div>

			<section class="min-w-0 self-start rounded-xl bg-card pb-3 {barOpen && !beside ? 'mb-[50vh]' : ''}">
				<h2 class="px-5 pt-5 text-xl font-semibold">{$_('reader.transcript')}</h2>
				<div
					bind:offsetHeight={searchHeight}
					class="sticky top-0 z-10 flex flex-wrap items-center gap-2.5 rounded-xl bg-card px-5 py-3"
				>
					<SearchField
						class="min-w-0 flex-1 basis-48"
						bind:value={query}
						placeholder={$_('reader.search.placeholder')}
						on:keydown={onSearchKeydown}
						on:clear={() => (query = '')}
					/>
					{#if terms.length}
						<div class="flex items-center gap-1">
							<span class="tabular-nums text-muted-foreground" role="status">
								{#if matches.length}
									{$_('reader.search.matches', {
										values: { current: matchCursor + 1, total: matches.length }
									})}
								{:else}
									{$_('reader.search.noMatches')}
								{/if}
							</span>
							<IconButton
								size="sm"
								title={$_('reader.search.prev')}
								disabled={!matches.length}
								on:click={() => stepMatch(-1)}><ChevronUp size={17} /></IconButton
							>
							<IconButton
								size="sm"
								title={$_('reader.search.next')}
								disabled={!matches.length}
								on:click={() => stepMatch(1)}><ChevronDown size={17} /></IconButton
							>
						</div>
					{/if}
					{#if $currentTranscription.translations.length > 0}
						<Select bind:value={language} aria-label={$_('reader.language')} class="min-w-[7.5rem]">
							<option value="original">
								{getLanguageLabel($currentTranscription.result.language, $locale)}
							</option>
							{#each $currentTranscription.translations as { targetLanguage } (targetLanguage)}
								<option value={targetLanguage}>{getLanguageLabel(targetLanguage, $locale)}</option>
							{/each}
						</Select>
					{/if}
				</div>
				<div bind:this={textColumn} class="space-y-1 px-2.5">
					{#each turns.slice(0, turnsToShow) as turn, index (turn.start + '-' + index)}
						<ReaderTurn
							{turn}
							terms={matching.has(index) ? terms : []}
							focused={index === focusedTurn}
							playing={index === playingTurn}
							onSeek={seekTo}
							onRename={openSpeakers}
							onCorrect={openCorrection}
							anchors={anchors.get(index) ?? []}
							activeAnchor={activeKey}
							onAnchor={(key) => bar.openItem(key)}
						/>
					{:else}
						<p class="px-2.5 py-6 text-muted-foreground">{$_('reader.empty')}</p>
					{/each}
				</div>
				{#if turnsToShow < turns.length}
					{#key turnsToShow}
						<div use:whenVisible={() => (turnsToShow += TURNS_PER_PAGE)} class="h-6" />
					{/key}
				{/if}
			</section>
		</div>

		<!-- No `type` hint: the file may be any of the supported audio formats, and a
		     wrong hint makes the browser skip the source. -->
		<audio
			bind:this={media}
			use:resilientMedia={mediaSrc}
			on:timeupdate={(e) => onTimeUpdate(e.target.currentTime)}
			on:canplay={() => (canPlay = true)}
			on:loadedmetadata={(e) => {
				canPlay = true;
				duration = e.target.duration;
			}}
			on:play={() => {
				paused = false;
				engaged = true;
			}}
			on:pause={() => (paused = true)}
			on:fatalerror={handleMediaError}
			on:reloading={(e) => (reloading = e.detail)}
			on:mediastatus={(e) => (mediaStatus = e.detail)}
			class="hidden"
		/>
		<PlayerBar
			bind:height={playerHeight}
			{paused}
			waiting={!canPlay || reloading || (!paused && isWaitingForAudio(mediaStatus))}
			time={shownTime}
			{duration}
			error={mediaError}
			status={mediaStatus}
			onToggle={togglePlay}
			onSeek={seekFromPlayer}
			onRate={(rate) => (media.playbackRate = rate)}
		>
			<IconButton title={$_('reader.locate')} on:click={goToPlayingTurn}>
				<LocateFixed size={18} />
			</IconButton>
		</PlayerBar>
	{/if}
</div>
