<script>
	import { onMount, tick } from 'svelte';
	import toast, { Toaster } from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { ArrowLeft, Check, Download, Pencil, Plus, Trash2, Upload } from 'lucide-svelte';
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
	import Input from '$lib/components/ui/Input.svelte';
	import SearchField from '$lib/components/ui/SearchField.svelte';
	import Spinner from '$lib/components/ui/Spinner.svelte';
	import ThemeToggle from '$lib/components/ui/ThemeToggle.svelte';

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
			? { id: t.id, term: t.term, soundsLike: t.soundsLike.join(', '), context: t.context }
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

<svelte:head><title>{$_('glossary.title')}</title></svelte:head>

<Toaster
	toastOptions={{
		style: 'background: var(--card); color: var(--foreground); border: 1px solid var(--border);'
	}}
/>

<div class="min-h-screen bg-background">
	<header class="sticky top-0 z-10 border-b border-border/50 bg-card/40 backdrop-blur-sm">
		<div class="mx-auto flex max-w-3xl items-center justify-between gap-4 px-4 py-3">
			<div class="flex min-w-0 items-center gap-3">
				<a
					href="/"
					title={$_('reader.back')}
					aria-label={$_('reader.back')}
					class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-border bg-muted text-muted-foreground transition-all hover:scale-105 hover:bg-secondary hover:text-foreground active:scale-95"
				>
					<ArrowLeft size={16} />
				</a>
				<h1 class="truncate text-[1rem] font-semibold text-foreground">{$_('glossary.title')}</h1>
			</div>
			<ThemeToggle />
		</div>
	</header>

	<main class="mx-auto max-w-3xl space-y-5 px-4 py-6">
		<p class="text-[0.85rem] text-muted-foreground">{$_('glossary.intro')}</p>

		{#if failed}
			<Banner variant="error" retryLabel={$_('common.refresh')} on:click={load}>
				{$_('glossary.loadFailed')}
			</Banner>
		{:else if loading}
			<div class="flex justify-center py-16 text-muted-foreground"><Spinner size={28} /></div>
		{:else}
			<div class="flex flex-wrap items-center gap-2">
				<Button size="sm" on:click={() => edit()}>
					<Plus size={14} />
					{$_('glossary.add')}
				</Button>
				<Button variant="secondary" size="sm" disabled={busy} on:click={() => fileInput.click()}>
					<Upload size={14} />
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
					<a
						href={GLOSSARY_EXPORT_URL}
						class="inline-flex items-center justify-center gap-2 rounded-xl border border-border bg-muted px-3 py-2 text-[0.8rem] font-semibold text-muted-foreground transition-all hover:bg-secondary hover:text-foreground focus:outline-none focus-visible:ring-2 focus-visible:ring-primary/40"
					>
						<Download size={14} />
						{$_('glossary.export')}
					</a>
					<SearchField
						class="min-w-[12rem] flex-1"
						bind:value={query}
						placeholder={$_('glossary.search')}
					/>
				{/if}
			</div>

			{#if draft}
				<form
					class="space-y-3 rounded-xl border border-primary/40 bg-card p-4"
					on:submit|preventDefault={save}
				>
					<div class="grid gap-3 sm:grid-cols-2">
						<div class="space-y-1">
							<label for="glossary-term" class="text-[0.78rem] font-medium text-foreground"
								>{$_('glossary.term')}</label
							>
							<Input id="glossary-term" bind:value={draft.term} maxlength="100" required />
						</div>
						<div class="space-y-1">
							<label for="glossary-context" class="text-[0.78rem] font-medium text-foreground"
								>{$_('glossary.context')}</label
							>
							<Input
								id="glossary-context"
								bind:value={draft.context}
								placeholder={$_('glossary.contextPlaceholder')}
							/>
						</div>
					</div>
					<div class="space-y-1">
						<label for="glossary-soundsLike" class="text-[0.78rem] font-medium text-foreground"
							>{$_('glossary.soundsLike')}</label
						>
						<Input
							id="glossary-soundsLike"
							bind:value={draft.soundsLike}
							placeholder={$_('glossary.soundsLikePlaceholder')}
						/>
						<span class="block text-[0.75rem] text-muted-foreground"
							>{$_('glossary.soundsLikeHint')}</span
						>
					</div>
					<div class="flex justify-end gap-2">
						<Button variant="secondary" size="sm" on:click={() => (draft = null)}>
							{$_('common.cancel')}
						</Button>
						<Button type="submit" size="sm" disabled={busy || !draft.term.trim()}>
							<Check size={14} />
							{$_('glossary.save')}
						</Button>
					</div>
				</form>
			{/if}

			{#if shown.length}
				<ul class="divide-y divide-border rounded-xl border border-border bg-card">
					{#each shown as t (t.id)}
						<li class="flex items-center gap-3 px-4 py-3">
							<div class="min-w-0 flex-1">
								<p class="break-words text-[0.9rem] text-foreground">
									<span class="font-semibold">{t.term}</span>
									{#if t.context}
										<span class="ml-1.5 text-[0.78rem] text-muted-foreground">{t.context}</span>
									{/if}
								</p>
								<p class="mt-0.5 break-words text-[0.78rem] text-muted-foreground">
									{t.soundsLike.length ? t.soundsLike.join(', ') : $_('glossary.noSoundsLike')}
								</p>
							</div>
							{#if deleting === t.id}
								<Button variant="secondary" size="sm" on:click={() => (deleting = null)}>
									{$_('common.cancel')}
								</Button>
								<Button variant="danger" size="sm" disabled={busy} on:click={() => remove(t.id)}>
									{$_('common.delete')}
								</Button>
							{:else}
								<IconButton
									title={$_('glossary.edit', { values: { term: t.term } })}
									aria-label={$_('glossary.edit', { values: { term: t.term } })}
									on:click={() => edit(t)}
								>
									<Pencil size={14} />
								</IconButton>
								<IconButton
									variant="danger"
									title={$_('glossary.delete', { values: { term: t.term } })}
									aria-label={$_('glossary.delete', { values: { term: t.term } })}
									on:click={() => (deleting = t.id)}
								>
									<Trash2 size={14} />
								</IconButton>
							{/if}
						</li>
					{/each}
				</ul>
			{:else}
				<p class="py-12 text-center text-[0.85rem] text-muted-foreground">
					{needle ? $_('glossary.noMatches') : $_('glossary.empty')}
				</p>
			{/if}
		{/if}
	</main>
</div>
