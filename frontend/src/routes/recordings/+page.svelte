<script>
	import { onDestroy, onMount } from 'svelte';
	import { _, locale } from 'svelte-i18n';
	import { Upload } from 'lucide-svelte';
	import { page } from '$app/stores';
	import { formatDay, formatLength, formatTime } from '$lib/dates';
	import { loadTranscriptions, serviceAvailable } from '$lib/live';
	import { STATUS, recordingDate, recordingState, recordingTitle } from '$lib/recordings';
	import { containsAll, fold, searchTerms, searchTranscripts } from '$lib/search';
	import { currentPage, dialog, loadingTranscriptions, transcriptions, uploadProgress } from '$lib/stores';
	import { requestDelete } from '$lib/utils';
	import SearchPassages from '$lib/components/SearchPassages.svelte';
	import Banner from '$lib/components/ui/Banner.svelte';
	import Button from '$lib/components/ui/Button.svelte';
	import Chips from '$lib/components/ui/Chips.svelte';
	import PageTitle from '$lib/components/ui/PageTitle.svelte';
	import Pagination from '$lib/components/ui/Pagination.svelte';
	import SearchField from '$lib/components/ui/SearchField.svelte';
	import Spinner from '$lib/components/ui/Spinner.svelte';

	const PER_PAGE = 10;
	const SEARCH_DELAY = 300; // ms after the last key

	let kind = 'all';

	// Titles are looked through here, what was said on the server.
	let searchText = '';
	let searchTimeout;
	let searchRequest;
	let searchState = 'idle'; // idle | searching | done | failed
	let found = new Map(); // transcription id -> where the search was found in its text

	$: terms = searchTerms(searchText);
	$: searching = terms.length > 0;
	$: shown = $transcriptions
		.filter((tr) => kind === 'all' || !!tr.meeting === (kind === 'meetings'))
		.filter((tr) => !searching || found.has(tr.id) || containsAll(fold(recordingTitle(tr)), terms))
		.sort((a, b) => recordingDate(b) - recordingDate(a));
	$: totalPages = Math.max(1, Math.ceil(shown.length / PER_PAGE));
	$: if (!$loadingTranscriptions && $currentPage > totalPages) $currentPage = totalPages;
	$: rows = searching ? shown : shown.slice(($currentPage - 1) * PER_PAGE, $currentPage * PER_PAGE);

	onMount(() => {
		loadTranscriptions(); // summaries and tasks may have changed
		searchText = $page.url.searchParams.get('q') ?? '';
		if (searchText) onSearchInput();
	});

	onDestroy(() => {
		clearTimeout(searchTimeout);
		searchRequest?.abort();
	});

	function onSearchInput() {
		clearTimeout(searchTimeout);
		searchRequest?.abort();
		found = new Map();
		rememberSearch();
		if (!searchTerms(searchText).length) {
			searchState = 'idle';
			return;
		}
		searchState = 'searching';
		searchTimeout = setTimeout(searchTexts, SEARCH_DELAY);
	}

	async function searchTexts() {
		const request = new AbortController();
		searchRequest = request;
		try {
			const results = await searchTranscripts(searchText, request.signal);
			if (request.signal.aborted) return;
			found = new Map(results.map((result) => [result.id, result]));
			searchState = 'done';
		} catch (error) {
			if (request.signal.aborted) return;
			console.error(error);
			searchState = 'failed';
		}
	}

	// Keeps the search in the address, so that it is still there when coming back from a
	// transcript.
	function rememberSearch() {
		const url = new URL(window.location.href);
		if (searchText.trim()) url.searchParams.set('q', searchText);
		else url.searchParams.delete('q');
		history.replaceState(history.state, '', url);
	}

	function meta(tr, locale, t) {
		const at = recordingDate(tr);
		return [
			t(tr.meeting ? 'recordings.meeting' : 'recordings.upload'),
			formatDay(at, locale),
			formatTime(at, locale),
			tr.duration && formatLength(tr.duration)
		]
			.filter(Boolean)
			.join(', ');
	}
</script>

<div class="max-w-4xl space-y-6">
	<PageTitle title={$_('nav.recordings')}>
		<Button disabled={!$serviceAvailable || $uploadProgress > 0} on:click={() => dialog.set({ name: 'transcribe' })}>
			<Upload size={17} />
			{$_('home.newTranscription')}
		</Button>
	</PageTitle>

	<div class="flex flex-wrap gap-2.5">
		<SearchField
			class="min-w-0 flex-1 basis-60"
			bind:value={searchText}
			placeholder={$_('home.search.placeholder')}
			on:input={onSearchInput}
			on:clear={onSearchInput}
		/>
		<Chips
			label={$_('recordings.show')}
			bind:value={kind}
			on:change={() => ($currentPage = 1)}
			options={[
				{ value: 'all', label: $_('recordings.all') },
				{ value: 'meetings', label: $_('nav.meetings') },
				{ value: 'uploads', label: $_('recordings.uploads') }
			]}
		/>
	</div>

	{#if searchState === 'failed'}
		<Banner variant="warning" retryLabel={$_('common.refresh')} on:click={onSearchInput}>
			{$_('home.search.failed')}
		</Banner>
	{:else if searching}
		<p class="flex items-center gap-2 text-[0.9375rem] text-muted-foreground" role="status">
			{#if searchState === 'searching'}
				<Spinner size={15} />
				{$_('home.search.searching')}
			{:else}
				{$_('home.search.results', { values: { count: shown.length } })}
				{#if terms.length > 1 && !searchText.includes('"')}{$_('home.search.phraseHint')}{/if}
			{/if}
		</p>
	{:else if searchText.trim()}
		<p class="text-[0.9375rem] text-warn">{$_('home.search.minChars')}</p>
	{/if}

	{#if $loadingTranscriptions}
		<div class="flex justify-center py-20 text-muted-foreground"><Spinner size={32} /></div>
	{:else if rows.length}
		<ul>
			{#each rows as tr (tr.id)}
				{@const state = recordingState(tr)}
				<li class="border-t border-border py-5">
					<div class="flex flex-wrap items-start justify-between gap-x-6 gap-y-2">
						<div class="min-w-0 flex-1 basis-72 space-y-1">
							<h2 class="break-words text-xl font-semibold">
								{#if tr.status === STATUS.done || tr.status === STATUS.translating}
									<a class="hover:underline" href="/read/{tr.id}">{recordingTitle(tr)}</a>
								{:else}
									{recordingTitle(tr)}
								{/if}
							</h2>
							{#if state === 'summary'}
								<p class="line-clamp-2 max-w-[65ch]">{tr.overview}</p>
							{:else}
								<p class={state === 'failed' ? 'font-semibold text-warn' : ''} role="status">
									{$_(`recordings.state.${state}`, { values: { percent: Math.round((tr.progress ?? 0) * 100) } })}
								</p>
							{/if}
							{#if state === 'running'}
								<div class="h-2 max-w-md overflow-hidden rounded-full bg-secondary">
									<div class="h-full bg-primary transition-[width]" style="width: {tr.progress * 100}%" />
								</div>
							{/if}
							<p class="text-[0.9375rem] text-muted-foreground">{meta(tr, $locale, $_)}</p>
						</div>
						{#if tr.openTasks}
							<span class="pt-1 font-semibold">
								{$_('recordings.openTasks', { values: { count: tr.openTasks } })}
							</span>
						{:else if state === 'names'}
							<Button variant="secondary" href="/read/{tr.id}?names">{$_('reader.renameSpeakers')}</Button>
						{:else if tr.status < STATUS.done}
							<Button variant="secondary" on:click={() => requestDelete(tr)}>{$_('common.delete')}</Button>
						{/if}
					</div>
					{#if searching && found.has(tr.id)}
						<SearchPassages result={found.get(tr.id)} query={searchText.trim()} {terms} />
					{/if}
				</li>
			{/each}
		</ul>
		{#if !searching}
			<Pagination
				bind:page={$currentPage}
				{totalPages}
				prevLabel={$_('home.pagination.first')}
				nextLabel={$_('home.pagination.last')}
			/>
		{/if}
	{:else if searchState !== 'searching'}
		<p class="border-t border-border py-5 text-muted-foreground">
			{$_($transcriptions.length ? 'home.empty.noResults' : 'home.empty.none')}
		</p>
	{/if}
</div>
