<script>
	import { onDestroy, onMount } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { currentTranscription } from '$lib/stores';
	import {
		buildSummaryMarkdown,
		copyText,
		createSummary,
		formatClockTime,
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
	import {
		AlertTriangle,
		ChevronDown,
		ChevronUp,
		Copy,
		Pencil,
		RefreshCw,
		Sparkles,
		Trash2,
		Users
	} from 'lucide-svelte';

	export let title = '';
	export let onSeek; // (time) => void
	export let onNameSpeakers; // () => void

	const POLL_INTERVAL = 3000;

	let enabled = false;
	let running = false;
	let error = '';
	let expanded = true;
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

	async function create() {
		if (summary && !confirm($_('reader.summary.confirmAgain'))) return;
		error = '';
		running = true;
		try {
			await createSummary(id, !ready);
			expanded = true;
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

	async function copy() {
		try {
			await copyText(
				buildSummaryMarkdown(summary, title, {
					actionItems: $_('reader.summary.actionItems'),
					decisions: $_('reader.summary.decisions'),
					topics: $_('reader.summary.topics'),
					openQuestions: $_('reader.summary.openQuestions')
				})
			);
			toast.success($_('reader.summary.copied'));
		} catch (err) {
			toast.error(err.message);
		}
	}
</script>

{#if enabled || summary}
	<section class="mb-6 rounded-xl border border-border bg-card p-4 text-[0.88rem] text-foreground/90">
		<div class="flex items-center justify-between gap-3">
			<h2 class="flex items-center gap-2 font-semibold text-foreground">
				<Sparkles size={15} class="text-primary" />
				{$_('reader.summary.title')}
			</h2>
			{#if summary}
				<div class="flex gap-1.5">
					<IconButton size="sm" title={$_('reader.summary.copy')} on:click={copy}>
						<Copy size={13} />
					</IconButton>
					{#if enabled && ready}
						<IconButton
							size="sm"
							title={$_('reader.summary.again')}
							disabled={running}
							on:click={create}
						>
							<RefreshCw size={13} />
						</IconButton>
					{/if}
					<IconButton
						size="sm"
						title={expanded ? $_('reader.summary.hide') : $_('reader.summary.show')}
						on:click={() => (expanded = !expanded)}
					>
						{#if expanded}<ChevronUp size={14} />{:else}<ChevronDown size={14} />{/if}
					</IconButton>
				</div>
			{/if}
		</div>

		{#if running}
			<p class="mt-3 flex items-center gap-2 text-muted-foreground" role="status">
				<Spinner size={16} />
				{$_('reader.summary.running')}
			</p>
		{:else if enabled && !ready}
			<div class="mt-3 space-y-3">
				<p class="text-muted-foreground">
					{#if labels.length}
						{$_('reader.summary.nameFirst', {
							values: { names: unnamed.map((label) => speakerName(label)).join(', ') }
						})}
					{:else}
						{$_('reader.summary.noSpeakers')}
					{/if}
				</p>
				<div class="flex flex-wrap gap-2">
					{#if labels.length}
						<Button size="sm" on:click={onNameSpeakers}>
							<Users size={14} />
							{$_('reader.summary.nameSpeakers')}
						</Button>
					{/if}
					<Button size="sm" variant="ghost" on:click={create}>{$_('reader.summary.anyway')}</Button>
				</div>
			</div>
		{:else if enabled && !summary}
			<Button size="sm" class="mt-3" on:click={create}>
				<Sparkles size={14} />
				{$_('reader.summary.create')}
			</Button>
		{/if}

		{#if error && !running}
			<p class="mt-3 text-red-400" role="alert">{$_('reader.summary.failed')}: {error}</p>
		{/if}

		{#if summary && expanded}
			{#if summary.stale && !running}
				<p class="mt-3 flex items-center gap-2 text-amber-500">
					<AlertTriangle size={14} class="shrink-0" />
					{$_('reader.summary.stale')}
				</p>
			{/if}

			<p class="mt-3 leading-6">{summary.overview}</p>

			<h3 class="mb-1.5 mt-5 font-semibold text-foreground">{$_('reader.summary.actionItems')}</h3>
			{#if summary.actionItems.length === 0}
				<p class="text-muted-foreground">{$_('reader.summary.noActionItems')}</p>
			{/if}
			<ul class="space-y-2">
				{#each summary.actionItems as item, index}
					<li class="group/item flex items-start gap-2.5">
						{#if editing === index}
							<form
								class="flex-1 space-y-2"
								on:submit|preventDefault={() => draft.task.trim() && change(index, draft)}
							>
								<Input
									bind:value={draft.task}
									placeholder={$_('reader.summary.task')}
									aria-label={$_('reader.summary.task')}
								/>
								<div class="flex gap-2">
									<Input
										bind:value={draft.owner}
										placeholder={$_('reader.summary.owner')}
										aria-label={$_('reader.summary.owner')}
									/>
									<Input
										bind:value={draft.due}
										placeholder={$_('reader.summary.due')}
										aria-label={$_('reader.summary.due')}
									/>
								</div>
								<div class="flex gap-2">
									<Button size="sm" type="submit" disabled={saving || !draft.task.trim()}>
										{$_('modals.segmentSpeakers.save')}
									</Button>
									<Button size="sm" variant="secondary" on:click={() => (editing = -1)}>
										{$_('common.cancel')}
									</Button>
								</div>
							</form>
						{:else}
							<Checkbox
								class="mt-1 shrink-0"
								checked={item.done}
								disabled={saving}
								aria-label={item.task}
								on:change={(e) => change(index, { done: e.target.checked })}
							/>
							<div class="min-w-0 flex-1 leading-6">
								<span class={item.done ? 'text-muted-foreground line-through' : ''} title={item.quote}>
									{#if item.owner}<strong>{item.owner}:</strong>{/if}
									{item.task}
								</span>
								{#if item.due}<span class="text-muted-foreground">({item.due})</span>{/if}
								{#if item.start !== undefined}
									<button
										type="button"
										class="font-mono text-[0.7rem] text-primary hover:underline"
										title={$_('reader.summary.jump')}
										on:click={() => onSeek(item.start)}>{formatClockTime(item.start)}</button
									>
								{/if}
								{#if !item.quote}
									<span
										class="inline-block align-middle text-amber-500"
										role="img"
										title={$_('reader.summary.unverified')}
										aria-label={$_('reader.summary.unverified')}
									>
										<AlertTriangle size={12} />
									</span>
								{/if}
							</div>
							<div
								class="flex shrink-0 gap-1 text-muted-foreground transition-opacity focus-within:opacity-100 sm:opacity-0 sm:group-hover/item:opacity-100"
							>
								<button
									type="button"
									class="p-1 hover:text-foreground"
									title={$_('reader.summary.edit')}
									aria-label={$_('reader.summary.edit')}
									disabled={saving}
									on:click={() => edit(index)}><Pencil size={12} /></button
								>
								<button
									type="button"
									class="p-1 hover:text-red-400"
									title={$_('reader.summary.remove')}
									aria-label={$_('reader.summary.remove')}
									disabled={saving}
									on:click={() => saveItems(summary.actionItems.filter((_item, i) => i !== index))}
									><Trash2 size={12} /></button
								>
							</div>
						{/if}
					</li>
				{/each}
			</ul>

			{#each sections as [key, points]}
				<h3 class="mb-1.5 mt-5 font-semibold text-foreground">{$_(`reader.summary.${key}`)}</h3>
				<ul class="list-disc space-y-1.5 pl-5 leading-6">
					{#each points as point}
						<li>
							{#if point.title}<strong>{point.title}:</strong>{/if}
							{point.text}
							{#if point.start !== undefined}
								<button
									type="button"
									class="font-mono text-[0.7rem] text-primary hover:underline"
									title={$_('reader.summary.jump')}
									on:click={() => onSeek(point.start)}>{formatClockTime(point.start)}</button
								>
							{/if}
						</li>
					{/each}
				</ul>
			{/each}
		{/if}
	</section>
{/if}
