<script>
	import { onDestroy, onMount } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import {
		checkTermSuggestions,
		getGlossary,
		getTermSuggestions,
		ignoreWord,
		learnTerm,
		unignoreWord
	} from '$lib/glossary';
	import { currentTranscription } from '$lib/stores';
	import { formatClockTime } from '$lib/utils';
	import Button from './ui/Button.svelte';
	import IconButton from './ui/IconButton.svelte';
	import Input from './ui/Input.svelte';
	import Spinner from './ui/Spinner.svelte';
	import { BookA, Check, ChevronDown, ChevronUp, EyeOff, Play } from 'lucide-svelte';

	export let onListen; // (time) => void

	const POLL_INTERVAL = 3000;
	const LEAD_IN = 1.5; // seconds to play before the word

	let enabled = false;
	let running = false;
	let error = '';
	let suggestions = [];
	let expanded = false;
	let showOrdinary = false;
	let busy = '';
	let drafts = {}; // the spelling in the field of each word
	let ignored = {}; // words ignored just now, which can still be undone
	let terms = [];
	let timer;
	let destroyed = false;

	$: id = $currentTranscription.id;
	$: likely = suggestions.filter((s) => s.kind !== 'ordinary');
	$: ordinary = suggestions.filter((s) => s.kind === 'ordinary');
	$: shown = showOrdinary ? suggestions : likely;
	$: openCount = likely.filter((s) => !ignored[s.word]).length;

	onMount(refresh);
	onDestroy(() => {
		destroyed = true;
		clearTimeout(timer);
	});

	async function refresh() {
		clearTimeout(timer);
		try {
			const state = await getTermSuggestions(id);
			if (destroyed) return;
			({ enabled, running, error } = state);
			// Words that were just ignored stay in the list, so that this can be undone.
			const kept = suggestions.filter((s) => ignored[s.word]);
			suggestions = [...state.suggestions, ...kept];
			for (const s of state.suggestions) {
				// A field the user has typed in keeps its text.
				if (!drafts[s.word]?.typed) drafts[s.word] = { text: s.correct || s.word, typed: false };
			}
		} catch (err) {
			console.warn('Could not load the suggested terms:', err);
			if (running) error = err.message;
			running = false;
		}
		if (running && !destroyed) timer = setTimeout(refresh, POLL_INTERVAL);
	}

	async function toggle() {
		expanded = !expanded;
		if (!expanded) return;
		getGlossary()
			.then((list) => (terms = list.map((t) => t.term)))
			.catch((err) => console.warn('Could not load the glossary:', err));
		if (!error) await check();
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

	async function change(word, action) {
		if (busy) return;
		busy = word;
		try {
			await action();
		} catch (err) {
			console.error('Glossary error:', err);
			const { code, value = '', term = '' } = err.problem ?? {};
			toast.error(
				code
					? $_(`glossary.problems.${code}`, { values: { value, term } })
					: $_('glossary.saveFailed'),
				{ duration: 6000 }
			);
		} finally {
			busy = '';
		}
	}

	const add = (s) =>
		change(s.word, async () => {
			const text = drafts[s.word].text.trim();
			// The word itself was confirmed: only a longer or other spelling is a misspelling.
			const saved = await learnTerm(text === s.word ? s.word : s.heard, text);
			if (!terms.includes(saved.term)) terms = [...terms, saved.term];
			suggestions = suggestions.filter((other) => other.word !== s.word);
			toast.success($_('reader.terms.added', { values: { term: saved.term } }));
			if (!running) refresh(); // the new term can explain other words, too
		});

	const ignore = (s) =>
		change(s.word, async () => {
			await ignoreWord(s.word);
			ignored = { ...ignored, [s.word]: true };
		});

	const undo = (s) =>
		change(s.word, async () => {
			await unignoreWord(s.word);
			ignored = { ...ignored, [s.word]: false };
		});

	// Splits a passage around the misspelling, to mark it.
	function split(passage, heard) {
		const at = passage.toLowerCase().indexOf(heard.toLowerCase());
		if (at < 0) return [passage, '', ''];
		return [passage.slice(0, at), passage.slice(at, at + heard.length), passage.slice(at + heard.length)];
	}
</script>

{#if suggestions.length}
	<section
		data-term-suggestions
		class="mb-6 rounded-xl border border-border bg-card p-4 text-[0.88rem] text-foreground/90"
	>
		<div class="flex items-center justify-between gap-3">
			<h2 class="flex items-center gap-2 font-semibold text-foreground">
				<BookA size={15} class="text-primary" />
				{$_('reader.terms.title')}
				<span class="font-normal text-muted-foreground tabular-nums">{openCount}</span>
			</h2>
			<IconButton
				size="sm"
				title={expanded ? $_('reader.terms.hide') : $_('reader.terms.show')}
				aria-expanded={expanded}
				on:click={toggle}
			>
				{#if expanded}<ChevronUp size={14} />{:else}<ChevronDown size={14} />{/if}
			</IconButton>
		</div>

		{#if expanded}
			<p class="mt-2 text-[0.8rem] text-muted-foreground">{$_('reader.terms.intro')}</p>

			{#if running}
				<p class="mt-3 flex items-center gap-2 text-muted-foreground" role="status">
					<Spinner size={16} />
					{$_('reader.terms.running')}
				</p>
			{:else if error}
				<div class="mt-3 flex flex-wrap items-center gap-3">
					<p class="text-red-400" role="alert">{$_('reader.terms.failed')}: {error}</p>
					<Button size="sm" variant="secondary" on:click={check}>{$_('reader.terms.retry')}</Button>
				</div>
			{/if}

			<datalist id="glossary-terms">
				{#each terms as term}<option value={term} />{/each}
			</datalist>

			<ul class="mt-3 divide-y divide-border">
				{#each shown as s (s.word)}
					{@const [before, marked, after] = split(s.excerpts[0], s.heard)}
					<li class="py-3" data-term={s.word}>
						{#if ignored[s.word]}
							<p class="flex items-center gap-3 text-muted-foreground">
								<span>{$_('reader.terms.ignored', { values: { word: s.word } })}</span>
								<button
									type="button"
									class="text-primary hover:underline"
									disabled={!!busy}
									on:click={() => undo(s)}>{$_('reader.terms.undo')}</button
								>
							</p>
						{:else}
							<div class="flex items-start gap-2">
								<IconButton
									size="sm"
									title={$_('reader.terms.listen', { values: { time: formatClockTime(s.start) } })}
									on:click={() => onListen(Math.max(0, s.start - LEAD_IN))}
								>
									<Play size={12} />
								</IconButton>
								<p class="min-w-0 flex-1 break-words leading-6 text-muted-foreground">
									{before}<mark class="rounded bg-amber-400/30 px-0.5 text-foreground">{marked}</mark
									>{after}
									{#if s.count > 1}
										<span class="whitespace-nowrap font-mono text-[0.7rem]">{s.count}×</span>
									{/if}
								</p>
							</div>
							<form class="mt-2 flex flex-wrap gap-2 sm:pl-9" on:submit|preventDefault={() => add(s)}>
								<div class="min-w-[10rem] flex-1">
									<Input
										value={drafts[s.word]?.text ?? s.word}
										list="glossary-terms"
										autocomplete="off"
										aria-label={$_('reader.terms.correct', { values: { word: s.heard } })}
										on:input={(e) => (drafts[s.word] = { text: e.target.value, typed: true })}
									/>
								</div>
								<Button
									size="sm"
									type="submit"
									disabled={!!busy || !drafts[s.word]?.text.trim()}
								>
									<Check size={14} />
									{$_('reader.terms.add')}
								</Button>
								<Button size="sm" variant="ghost" disabled={!!busy} on:click={() => ignore(s)}>
									<EyeOff size={14} />
									{$_('reader.terms.ignore')}
								</Button>
							</form>
						{/if}
					</li>
				{/each}
			</ul>

			{#if ordinary.length}
				<button
					type="button"
					class="mt-2 text-[0.8rem] text-primary hover:underline"
					on:click={() => (showOrdinary = !showOrdinary)}
				>
					{showOrdinary
						? $_('reader.terms.hideOrdinary')
						: $_('reader.terms.showOrdinary', { values: { count: ordinary.length } })}
				</button>
			{/if}
		{/if}
	</section>
{/if}
