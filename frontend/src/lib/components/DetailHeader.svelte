<script>
	import { _, locale } from 'svelte-i18n';
	import { ArrowLeft, Ellipsis } from 'lucide-svelte';
	import { page } from '$app/stores';
	import { formatDay, formatLength, formatTime } from '$lib/dates';
	import { languages } from '$lib/live';
	import { STATUS, recordingDate, recordingTitle } from '$lib/recordings';
	import { dialog } from '$lib/stores';
	import { requestDelete, speakerLabels, speakerName } from '$lib/utils';
	import Button from './ui/Button.svelte';

	// The top of the page of a recording: what it is, and what can be done with it.
	export let tr;
	export let editing = false;
	export let onSpeakers = null; // () => void, on the page itself instead of a new one
	export let onSummary = null; // () => void, writes the summary again
	export let guard = async () => true; // whether unsaved changes are out of the way

	const MAX_NAMES = 4;

	let menuOpen = false;
	let menu;

	$: query = $page.url.searchParams.get('q');
	$: labels = speakerLabels(tr.result?.segments);
	$: names = [...new Set(labels.map((label) => speakerName(label, tr.speakerNames)))];
	$: date = recordingDate(tr);
	$: meta = [
		formatDay(date, $locale),
		formatTime(date, $locale),
		tr.result?.duration && formatLength(tr.result.duration),
		...names.slice(0, MAX_NAMES),
		names.length > MAX_NAMES && `+${names.length - MAX_NAMES}`
	]
		.filter(Boolean)
		.join(', ');

	$: actions = [
		labels.length && {
			label: 'reader.renameSpeakers',
			run: onSpeakers,
			href: onSpeakers ? null : `/read/${tr.id}?names`
		},
		$languages.length && tr.status === STATUS.done && { label: 'detail.translate', dialog: 'translate' },
		{ label: 'transcription.actions.rename', dialog: 'rename' },
		onSummary && { label: 'detail.summaryAgain', run: onSummary },
		{ label: 'detail.replace', dialog: 'json' },
		{ label: 'common.delete', run: () => requestDelete(tr), danger: true }
	].filter(Boolean);

	async function pick(action) {
		menuOpen = false;
		if (action.run) action.run();
		else if (await guard()) dialog.set({ name: action.dialog, tr });
	}

	const itemClass =
		'flex min-h-11 w-full items-center rounded-lg px-3 text-left font-semibold hover:bg-secondary';
</script>

<svelte:window
	on:click={(e) => menuOpen && !menu.contains(e.target) && (menuOpen = false)}
	on:keydown={(e) => e.key === 'Escape' && (menuOpen = false)}
/>

<header class="space-y-3">
	<a
		href={query ? `/recordings?q=${encodeURIComponent(query)}` : '/recordings'}
		class="-ml-2 inline-flex min-h-11 items-center gap-2 rounded-lg px-2 font-semibold hover:bg-secondary"
	>
		<ArrowLeft size={17} />
		{$_('nav.recordings')}
	</a>
	<div class="flex flex-wrap items-end justify-between gap-x-6 gap-y-4">
		<div class="min-w-0 flex-1 basis-80">
			<h1 class="break-words text-3xl font-bold tracking-tight">{recordingTitle(tr)}</h1>
			<p class="text-muted-foreground">{meta}</p>
		</div>
		<div class="flex flex-wrap gap-2.5">
			<div class="inline-flex rounded-lg border border-edge">
				{#each [['/read/', 'transcription.actions.read', !editing], ['/editor/', 'transcription.actions.edit', editing]] as [path, label, current]}
					<a
						href="{path}{tr.id}"
						aria-current={current ? 'page' : undefined}
						data-sveltekit-preload-data="off"
						class="-m-px inline-flex min-h-11 items-center rounded-lg px-3.5 text-[0.9375rem] font-semibold {current
							? 'bg-primary text-primary-foreground'
							: 'hover:bg-secondary'}">{$_(label)}</a
					>
				{/each}
			</div>
			<Button
				variant="secondary"
				on:click={() => dialog.set({ name: 'export', tr, format: editing ? 'srt' : 'dialog' })}
			>
				{$_('detail.export')}
			</Button>
			<div class="relative" bind:this={menu}>
				<Button variant="secondary" aria-expanded={menuOpen} on:click={() => (menuOpen = !menuOpen)}>
					<Ellipsis size={17} />
					{$_('detail.more')}
				</Button>
				{#if menuOpen}
					<ul
						class="absolute right-0 z-30 mt-1.5 w-64 rounded-xl border border-border bg-card p-1.5 shadow-lg max-sm:left-0 max-sm:right-auto"
					>
						{#each actions as action (action.label)}
							<li>
								{#if action.href}
									<a class={itemClass} href={action.href}>{$_(action.label)}</a>
								{:else}
									<button
										type="button"
										class="{itemClass} {action.danger ? 'text-live' : ''}"
										on:click={() => pick(action)}>{$_(action.label)}</button
									>
								{/if}
							</li>
						{/each}
					</ul>
				{/if}
			</div>
		</div>
	</div>
	{#if tr.status === STATUS.translating}
		<p role="status">{$_('detail.translating')}</p>
	{/if}
</header>
