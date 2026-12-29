<script>
	import { tick } from 'svelte';
	import { _ } from 'svelte-i18n';
	import Button from './ui/Button.svelte';
	import Checkbox from './ui/Checkbox.svelte';
	import IconButton from './ui/IconButton.svelte';
	import Input from './ui/Input.svelte';
	import Spinner from './ui/Spinner.svelte';
	import { EyeOff, Pause, Play } from 'lucide-svelte';

	// One word to correct: a line to read, or a form while it is open.
	export let item;
	export let draft = null; // {text, typed, all, remember}, set while the card is open
	export let busy = false;
	export let onOpen = null; // () => void
	export let onClose = null;
	export let onSave = null;
	export let onIgnore;
	export let onListen;
	export let playing = false; // this word is being heard
	export let waiting = false; // its audio is still loading

	let input;
	$: if (draft && input) focusInput(input);
	let focused = null;
	async function focusInput(element) {
		if (focused === element) return;
		focused = element;
		await tick();
		const field = element.querySelector('input');
		field?.focus({ preventScroll: true });
		field?.select();
	}

	$: text = draft?.text.trim() ?? '';
	// Confirming the word as it is only makes sense for adding it to the glossary.
	$: canSave = !busy && text !== '' && (text !== item.heard || draft?.remember);
</script>

<div
	class="rounded-xl border bg-card p-3 text-[0.85rem] text-foreground shadow-sm transition-colors {draft
		? 'border-primary/50 ring-1 ring-primary/30'
		: 'border-border'}"
>
	<div class="flex items-center gap-2">
		<button
			type="button"
			title={playing
				? $_('modals.speakers.pause')
				: $_('reader.corrector.listen', { values: { word: item.heard } })}
			aria-pressed={playing}
			on:click={onListen}
			class="flex h-7 shrink-0 items-center justify-center gap-1.5 rounded-full text-[0.78rem] font-semibold transition-colors {draft
				? 'order-last px-3'
				: 'w-7'} {playing
				? 'bg-primary text-primary-foreground hover:bg-primary/90'
				: 'bg-primary/15 text-primary hover:bg-primary/25'}"
		>
			{#if waiting}<Spinner size={12} />{:else if playing}<Pause size={12} />{:else}<Play
					size={12}
				/>{/if}
			{#if draft}{$_('reader.corrector.play')}{/if}
		</button>
		<button
			type="button"
			class="min-w-0 flex-1 break-words text-left leading-5"
			aria-expanded={!!draft}
			on:click={() => (draft ? onClose() : onOpen())}
		>
			<span class="font-medium">{item.heard}</span>
			{#if !draft && item.correct}
				<span class="text-muted-foreground">→ {item.correct}?</span>
			{/if}
			{#if item.places.length > 1}
				<span class="font-mono text-[0.7rem] text-muted-foreground">{item.places.length}×</span>
			{/if}
		</button>
	</div>

	{#if draft}
		<!-- svelte-ignore a11y-no-noninteractive-element-interactions -->
		<form
			bind:this={input}
			class="mt-2.5 space-y-2.5"
			on:submit|preventDefault={() => canSave && onSave()}
			on:keydown={(e) => {
				if (e.key !== 'Escape') return;
				e.stopPropagation();
				onClose();
			}}
		>
			<Input
				value={draft.text}
				list="glossary-terms"
				autocomplete="off"
				class="!py-2"
				aria-label={$_('reader.corrector.field', { values: { word: item.heard } })}
				on:input={(e) => (draft = { ...draft, text: e.target.value, typed: true })}
			/>
			{#if item.places.length > 1 && text !== item.heard}
				<!-- svelte-ignore a11y-label-has-associated-control -->
				<label class="flex cursor-pointer items-start gap-2">
					<Checkbox
						class="mt-0.5 shrink-0"
						checked={draft.all}
						on:change={(e) => (draft = { ...draft, all: e.target.checked })}
					/>
					{$_('reader.corrector.all', { values: { count: item.places.length } })}
				</label>
			{/if}
			{#if item.canRemember}
				<!-- svelte-ignore a11y-label-has-associated-control -->
				<label class="flex cursor-pointer items-start gap-2">
					<Checkbox
						class="mt-0.5 shrink-0"
						checked={draft.remember}
						on:change={(e) => (draft = { ...draft, remember: e.target.checked })}
					/>
					{text === item.heard ? $_('reader.corrector.isRight') : $_('reader.corrector.remember')}
				</label>
				{#if draft.remember && item.common && text !== item.heard}
					<p class="text-[0.75rem] text-amber-500">
						{$_('reader.corrector.common', { values: { word: item.heard } })}
					</p>
				{/if}
			{/if}
			<div class="flex flex-wrap items-center gap-2">
				<Button size="sm" type="submit" disabled={!canSave}>{$_('glossary.save')}</Button>
				<Button size="sm" variant="secondary" on:click={onClose}>{$_('common.cancel')}</Button>
				{#if item.word}
					<IconButton
						size="sm"
						class="ml-auto"
						title={$_('reader.corrector.ignore')}
						disabled={busy}
						on:click={onIgnore}
					>
						<EyeOff size={13} />
					</IconButton>
				{/if}
			</div>
		</form>
	{:else}
		<div class="mt-2 flex gap-2">
			<Button size="sm" class="!py-1.5" on:click={onOpen}>{$_('reader.corrector.correct')}</Button>
			<Button size="sm" class="!py-1.5" variant="ghost" disabled={busy} on:click={onIgnore}>
				{$_('reader.corrector.ignore')}
			</Button>
		</div>
	{/if}
</div>
