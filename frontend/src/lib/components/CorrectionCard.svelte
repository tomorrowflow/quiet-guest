<script>
	import { tick } from 'svelte';
	import { _ } from 'svelte-i18n';
	import Button from './ui/Button.svelte';
	import Checkbox from './ui/Checkbox.svelte';
	import Input from './ui/Input.svelte';
	import Spinner from './ui/Spinner.svelte';
	import { Pause, Play } from 'lucide-svelte';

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

<div class={draft ? 'rounded-xl bg-card p-4' : 'border-t border-border pt-3'}>
	<div class="flex items-center gap-3">
		<button
			type="button"
			class="min-w-0 flex-1 break-words text-left"
			aria-expanded={!!draft}
			on:click={() => (draft ? onClose() : onOpen())}
		>
			<span class="text-[1.0625rem] font-semibold">{item.heard}</span>
			{#if item.places.length > 1}
				<span class="text-sm tabular-nums text-muted-foreground">{item.places.length}×</span>
			{/if}
			{#if !draft && item.correct}
				<span class="block text-[0.9375rem] text-muted-foreground">
					{$_('reader.corrector.perhaps', { values: { word: item.correct } })}
				</span>
			{/if}
		</button>
		<Button
			variant={draft ? 'secondary' : 'ghost'}
			class={draft ? '' : '!px-3'}
			title={playing
				? $_('modals.speakers.pause')
				: $_('reader.corrector.listen', { values: { word: item.heard } })}
			aria-label={playing
				? $_('modals.speakers.pause')
				: $_('reader.corrector.listen', { values: { word: item.heard } })}
			aria-pressed={playing}
			on:click={onListen}
		>
			{#if waiting}<Spinner size={16} />{:else if playing}<Pause size={16} />{:else}<Play size={16} />{/if}
			{#if draft}{$_('reader.corrector.play')}{/if}
		</Button>
		{#if !draft}
			<Button variant="ghost" class="!px-2" disabled={busy} on:click={onIgnore}>
				{$_('reader.corrector.ignore')}
			</Button>
			<Button variant="secondary" on:click={onOpen}>{$_('reader.corrector.correct')}</Button>
		{/if}
	</div>

	{#if draft}
		<!-- svelte-ignore a11y-no-noninteractive-element-interactions -->
		<form
			bind:this={input}
			class="mt-3 space-y-3"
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
				aria-label={$_('reader.corrector.field', { values: { word: item.heard } })}
				on:input={(e) => (draft = { ...draft, text: e.target.value, typed: true })}
			/>
			{#if item.places.length > 1 && text !== item.heard}
				<!-- svelte-ignore a11y-label-has-associated-control -->
				<label class="flex cursor-pointer items-start gap-2.5">
					<Checkbox
						class="mt-0.5"
						checked={draft.all}
						on:change={(e) => (draft = { ...draft, all: e.target.checked })}
					/>
					{$_('reader.corrector.all', { values: { count: item.places.length } })}
				</label>
			{/if}
			{#if item.canRemember}
				<!-- svelte-ignore a11y-label-has-associated-control -->
				<label class="flex cursor-pointer items-start gap-2.5">
					<Checkbox
						class="mt-0.5"
						checked={draft.remember}
						on:change={(e) => (draft = { ...draft, remember: e.target.checked })}
					/>
					{text === item.heard ? $_('reader.corrector.isRight') : $_('reader.corrector.remember')}
				</label>
				{#if draft.remember && item.common && text !== item.heard}
					<p class="text-sm text-warn">
						{$_('reader.corrector.common', { values: { word: item.heard } })}
					</p>
				{/if}
			{/if}
			<div class="flex flex-wrap justify-end gap-2.5">
				{#if item.word}
					<Button variant="ghost" class="mr-auto !px-0" disabled={busy} on:click={onIgnore}>
						{$_('reader.corrector.ignore')}
					</Button>
				{/if}
				<Button variant="secondary" on:click={onClose}>{$_('common.cancel')}</Button>
				<Button type="submit" disabled={!canSave}>{$_('common.save')}</Button>
			</div>
		</form>
	{/if}
</div>
