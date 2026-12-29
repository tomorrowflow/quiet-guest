<script>
	import { onMount, tick } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { Pencil, Plus, Trash2 } from 'lucide-svelte';
	import {
		GLOSSARY_EXPORT_URL,
		deleteTerm,
		getGlossary,
		importGlossary,
		saveTerm
	} from '$lib/glossary';
	import Banner from '$lib/components/ui/Banner.svelte';
	import Button from '$lib/components/ui/Button.svelte';
	import IconButton from '$lib/components/ui/IconButton.svelte';
	import PageTitle from '$lib/components/ui/PageTitle.svelte';
	import Input from '$lib/components/ui/Input.svelte';
	import SearchField from '$lib/components/ui/SearchField.svelte';
	import Spinner from '$lib/components/ui/Spinner.svelte';

	let terms = [];
	let loading = true;
	let failed = false;
	let query = '';
	let busy = false;
	let draft = null; // the term being added (without id) or edited
	let deleting = null; // id of the term whose deletion has to be confirmed
	let fileInput;

	$: needle = query.trim().toLowerCase();
	$: shown = needle
		? terms.filter((t) =>
				[t.term, t.context, ...t.soundsLike].some((text) => text.toLowerCase().includes(needle))
		  )
		: terms;

	const sorted = (list) => [...list].sort((a, b) => a.term.localeCompare(b.term));

	onMount(load);

	async function load() {
		loading = true;
		failed = false;
		try {
			terms = sorted(await getGlossary());
		} catch (error) {
			console.error('Error loading the glossary:', error);
			failed = true;
		} finally {
			loading = false;
		}
	}

	function showError(error, fallback) {
		console.error('Glossary error:', error);
		const { code, value = '', term = '' } = error.problem ?? {};
		toast.error(code ? $_(`glossary.problems.${code}`, { values: { value, term } }) : fallback, {
			duration: code ? 6000 : 3000
		});
	}

	async function edit(t = null) {
		deleting = null;
		draft = t
			? { id: t.id, was: t.term, term: t.term, soundsLike: t.soundsLike.join(', '), context: t.context }
			: { term: '', soundsLike: '', context: '' };
		await tick();
		document.getElementById('glossary-term')?.focus();
	}

	async function save() {
		if (busy || !draft.term.trim()) return;
		busy = true;
		try {
			const saved = await saveTerm({ ...draft, soundsLike: draft.soundsLike.split(',') });
			terms = sorted([...terms.filter((t) => t.id !== saved.id), saved]);
			draft = null;
		} catch (error) {
			showError(error, $_('glossary.saveFailed'));
		} finally {
			busy = false;
		}
	}

	async function remove(id) {
		if (busy) return;
		busy = true;
		try {
			await deleteTerm(id);
			terms = terms.filter((t) => t.id !== id);
			deleting = null;
		} catch (error) {
			showError(error, $_('glossary.deleteFailed'));
		} finally {
			busy = false;
		}
	}

	async function importFile(e) {
		const file = e.target.files[0];
		e.target.value = ''; // so that the same file can be picked again
		if (!file || busy) return;
		busy = true;
		try {
			const result = await importGlossary(file);
			terms = sorted(result.terms);
			toast.success($_('glossary.imported', { values: { count: result.imported } }));
		} catch (error) {
			showError(error, $_('glossary.importFailed'));
		} finally {
			busy = false;
		}
	}
</script>

<div class="max-w-4xl space-y-6">
	<PageTitle title={$_('glossary.title')}>
		<Button disabled={loading || failed} on:click={() => edit()}>
			<Plus size={17} />
			{$_('glossary.add')}
		</Button>
	</PageTitle>
	<p class="max-w-[62ch] text-muted-foreground">{$_('glossary.intro')}</p>

	{#if failed}
		<Banner retryLabel={$_('common.refresh')} on:click={load}>{$_('glossary.loadFailed')}</Banner>
	{:else if loading}
		<div class="flex justify-center py-16 text-muted-foreground"><Spinner size={32} /></div>
	{:else}
		{#if draft}
			<form class="space-y-4 rounded-xl bg-card p-5" on:submit|preventDefault={save}>
				<h2 class="text-lg font-semibold">
					{draft.id ? $_('glossary.edit', { values: { term: draft.was } }) : $_('glossary.new')}
				</h2>
				<div class="grid gap-4 sm:grid-cols-2">
					<div class="space-y-1.5">
						<label for="glossary-term" class="text-sm font-semibold">{$_('glossary.term')}</label>
						<Input id="glossary-term" bind:value={draft.term} maxlength="100" required />
					</div>
					<div class="space-y-1.5">
						<label for="glossary-context" class="text-sm font-semibold">{$_('glossary.context')}</label>
						<Input
							id="glossary-context"
							bind:value={draft.context}
							placeholder={$_('glossary.contextPlaceholder')}
						/>
					</div>
				</div>
				<div class="space-y-1.5">
					<label for="glossary-soundsLike" class="text-sm font-semibold">{$_('glossary.soundsLike')}</label>
					<Input
						id="glossary-soundsLike"
						bind:value={draft.soundsLike}
						placeholder={$_('glossary.soundsLikePlaceholder')}
					/>
					<p class="text-sm text-muted-foreground">{$_('glossary.soundsLikeHint')}</p>
				</div>
				<div class="flex justify-end gap-2.5">
					<Button variant="secondary" on:click={() => (draft = null)}>{$_('common.cancel')}</Button>
					<Button type="submit" disabled={busy || !draft.term.trim()}>{$_('glossary.save')}</Button>
				</div>
			</form>
		{/if}

		<div class="flex flex-wrap gap-2.5">
			{#if terms.length}
				<SearchField class="min-w-0 flex-1 basis-60" bind:value={query} placeholder={$_('glossary.search')} />
			{/if}
			<Button variant="secondary" disabled={busy} on:click={() => fileInput.click()}>
				{$_('glossary.import')}
			</Button>
			<input
				bind:this={fileInput}
				type="file"
				accept=".csv,text/csv"
				class="hidden"
				aria-label={$_('glossary.import')}
				on:change={importFile}
			/>
			{#if terms.length}
				<Button variant="secondary" href={GLOSSARY_EXPORT_URL}>{$_('glossary.export')}</Button>
			{/if}
		</div>

		<ul>
			{#each shown as t (t.id)}
				<li class="flex items-center gap-3 border-t border-border py-3.5">
					<div class="min-w-0 flex-1 break-words">
						<p>
							<span class="text-lg font-semibold">{t.term}</span>
							{#if t.context}<span class="text-[0.9375rem] text-muted-foreground">{t.context}</span>{/if}
						</p>
						<p class="text-[0.9375rem] text-muted-foreground">
							{t.soundsLike.length
								? `${$_('glossary.soundsLike')}: ${t.soundsLike.join(', ')}`
								: $_('glossary.noSoundsLike')}
						</p>
					</div>
					{#if deleting === t.id}
						<Button variant="secondary" on:click={() => (deleting = null)}>{$_('common.cancel')}</Button>
						<Button variant="danger" disabled={busy} on:click={() => remove(t.id)}>
							{$_('common.delete')}
						</Button>
					{:else}
						<IconButton title={$_('glossary.edit', { values: { term: t.term } })} on:click={() => edit(t)}>
							<Pencil size={17} />
						</IconButton>
						<IconButton
							title={$_('glossary.delete', { values: { term: t.term } })}
							on:click={() => (deleting = t.id)}
						>
							<Trash2 size={17} />
						</IconButton>
					{/if}
				</li>
			{:else}
				<li class="border-t border-border py-5 text-muted-foreground">
					{needle ? $_('glossary.noMatches') : $_('glossary.empty')}
				</li>
			{/each}
		</ul>
	{/if}
</div>
