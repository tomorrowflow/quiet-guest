<script>
	import { onDestroy, onMount } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { ask } from '$lib/confirm';
	import { formatPosition } from '$lib/dates';
	import { currentTranscription } from '$lib/stores';
	import {
		createSummary,
		getSummary,
		saveActionItems,
		speakerLabels,
		speakerName
	} from '$lib/utils';
	import Button from './ui/Button.svelte';
	import Checkbox from './ui/Checkbox.svelte';
	import IconButton from './ui/IconButton.svelte';
	import Input from './ui/Input.svelte';
	import Spinner from './ui/Spinner.svelte';
	import { Pencil, Trash2 } from 'lucide-svelte';

	export let onSeek; // (time) => void
	export let onNameSpeakers; // () => void
	export let canRepeat = false; // out: whether the summary can be written again

	const POLL_INTERVAL = 3000;

	let enabled = false;
	let running = false;
	let error = '';
	let loaded = false;
	let saving = false;
	let editing = -1;
	let draft = {};
	let timer;
	let destroyed = false;

	$: id = $currentTranscription.id;
	$: summary = $currentTranscription.summary;
	// A summary comes after diarization and after naming the speakers: without names
	// the tasks could not be assigned to anybody.
	$: labels = speakerLabels($currentTranscription.result?.segments);
	$: unnamed = labels.filter((label) => !$currentTranscription.speakerNames?.[label]?.trim());
	$: ready = labels.length > 0 && unnamed.length === 0;
	$: canRepeat = enabled && ready && !!summary && !running;
	$: sections = [
		['decisions', summary?.decisions],
		['topics', summary?.topics],
		['openQuestions', summary?.openQuestions]
	].filter(([, points]) => points?.length);

	onMount(refresh);
	onDestroy(() => {
		destroyed = true;
		clearTimeout(timer);
	});

	async function refresh() {
		clearTimeout(timer);
		try {
			const state = await getSummary(id);
			if (destroyed) return;
			loaded = true;
			enabled = state.enabled;
			running = state.running;
			error = state.error;
			if (state.summary && state.summary.id !== summary?.id) {
				editing = -1;
				$currentTranscription.summary = state.summary;
			}
		} catch (err) {
			console.warn('Could not load the summary state:', err);
		}
		if (running && !destroyed) timer = setTimeout(refresh, POLL_INTERVAL);
	}

	export async function create() {
		if (summary) {
			const sure = await ask({
				title: $_('detail.summaryAgain'),
				text: $_('reader.summary.confirmAgain'),
				yes: $_('reader.summary.again')
			});
			if (sure !== 'yes') return;
		}
		error = '';
		running = true;
		try {
			await createSummary(id, !ready);
			timer = setTimeout(refresh, POLL_INTERVAL);
		} catch (err) {
			running = false;
			error = err.message;
		}
	}

	async function saveItems(items) {
		saving = true;
		try {
			await saveActionItems(id, summary.id, items);
			$currentTranscription.summary = { ...summary, actionItems: items };
			editing = -1;
		} catch (err) {
			console.error(err);
			toast.error($_('reader.summary.saveFailed'));
			$currentTranscription.summary = { ...summary }; // puts a ticked box back
		} finally {
			saving = false;
		}
	}

	const change = (index, patch) =>
		saveItems(summary.actionItems.map((item, i) => (i === index ? { ...item, ...patch } : item)));

	function edit(index) {
		const { task, owner, due } = summary.actionItems[index];
		draft = { task, owner, due };
		editing = index;
	}
</script>

<div class="space-y-6">
	{#if running}
		<p class="flex items-center gap-2 text-muted-foreground" role="status">
			<Spinner size={16} />
			{$_('reader.summary.running')}
		</p>
	{:else if enabled && !ready}
		<div class="space-y-3">
			<p>
				{#if labels.length}
					{$_('reader.summary.nameFirst', {
						values: { names: unnamed.map((label) => speakerName(label)).join(', ') }
					})}
				{:else}
					{$_('reader.summary.noSpeakers')}
				{/if}
			</p>
			<div class="flex flex-wrap gap-2.5">
				{#if labels.length}
					<Button on:click={onNameSpeakers}>{$_('reader.summary.nameSpeakers')}</Button>
				{/if}
				<Button variant="secondary" on:click={create}>{$_('reader.summary.anyway')}</Button>
			</div>
		</div>
	{:else if enabled && !summary}
		<Button on:click={create}>{$_('reader.summary.create')}</Button>
	{:else if loaded && !summary}
		<p class="text-muted-foreground">{$_('reader.summary.notSetUp')}</p>
	{/if}

	{#if error && !running}
		<p class="text-warn" role="alert">{$_('reader.summary.failed')}: {error}</p>
	{/if}

	{#if summary}
		{#if summary.stale && !running}
			<p class="text-warn">
				{$_('reader.summary.stale')}
				{#if canRepeat}
					<button type="button" class="font-semibold underline" on:click={create}>
						{$_('reader.summary.again')}
					</button>
				{/if}
			</p>
		{/if}

		<p class="text-lg leading-relaxed">{summary.overview}</p>

		<section>
			<h2 class="mb-3 text-xl font-semibold">{$_('nav.tasks')}</h2>
			<ul>
				{#each summary.actionItems as item, index}
					<li class="border-t border-border py-3">
						{#if editing === index}
							<form
								class="space-y-3"
								on:submit|preventDefault={() => draft.task.trim() && change(index, draft)}
							>
								<div class="space-y-1.5">
									<label class="text-sm font-semibold" for="task">{$_('reader.summary.task')}</label>
									<Input id="task" bind:value={draft.task} />
								</div>
								<div class="grid gap-3 sm:grid-cols-2">
									<div class="space-y-1.5">
										<label class="text-sm font-semibold" for="task-owner">{$_('reader.summary.owner')}</label>
										<Input id="task-owner" bind:value={draft.owner} />
									</div>
									<div class="space-y-1.5">
										<label class="text-sm font-semibold" for="task-due">{$_('reader.summary.due')}</label>
										<Input id="task-due" bind:value={draft.due} />
									</div>
								</div>
								<div class="flex flex-wrap items-center gap-2.5">
									<IconButton
										class="mr-auto"
										title={$_('reader.summary.remove')}
										disabled={saving}
										on:click={() => saveItems(summary.actionItems.filter((_item, i) => i !== index))}
										><Trash2 size={17} /></IconButton
									>
									<Button variant="secondary" on:click={() => (editing = -1)}>{$_('common.cancel')}</Button>
									<Button type="submit" disabled={saving || !draft.task.trim()}>{$_('common.save')}</Button>
								</div>
							</form>
						{:else}
							<div class="flex items-start gap-3">
								<Checkbox
									class="mt-0.5"
									checked={item.done}
									disabled={saving}
									aria-label={item.task}
									on:change={(e) => change(index, { done: e.target.checked })}
								/>
								<div class="min-w-0 flex-1">
									<p
										class="font-semibold {item.done ? 'text-muted-foreground line-through' : ''}"
										title={item.quote}
									>
										{item.task}
									</p>
									<p class="text-[0.9375rem] text-muted-foreground">
										{[item.owner, item.due].filter(Boolean).join(', ')}
										{#if item.start !== undefined}
											<button
												type="button"
												class="tabular-nums text-live underline underline-offset-4"
												title={$_('reader.summary.jump')}
												on:click={() => onSeek(item.start)}>{formatPosition(item.start)}</button
											>
										{/if}
									</p>
									{#if !item.quote}
										<p class="text-[0.9375rem] text-warn">{$_('reader.summary.unverified')}</p>
									{/if}
								</div>
								<IconButton
									size="sm"
									title={$_('reader.summary.edit')}
									disabled={saving}
									on:click={() => edit(index)}><Pencil size={15} /></IconButton
								>
							</div>
						{/if}
					</li>
				{:else}
					<li class="border-t border-border py-3 text-muted-foreground">
						{$_('reader.summary.noActionItems')}
					</li>
				{/each}
			</ul>
		</section>

		{#each sections as [key, points]}
			<section>
				<h2 class="mb-3 text-xl font-semibold">{$_(`reader.summary.${key}`)}</h2>
				<ul>
					{#each points as point}
						<li class="border-t border-border py-3">
							{#if point.title}<strong>{point.title}:</strong>{/if}
							{point.text}
							{#if point.start !== undefined}
								<button
									type="button"
									class="tabular-nums text-live underline underline-offset-4"
									title={$_('reader.summary.jump')}
									on:click={() => onSeek(point.start)}>{formatPosition(point.start)}</button
								>
							{/if}
						</li>
					{/each}
				</ul>
			</section>
		{/each}
	{/if}
</div>
