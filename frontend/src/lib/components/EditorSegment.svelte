<script>
	import { _ } from 'svelte-i18n';
	import { ArrowDownToLine, ArrowUpToLine, Clock, Split, Trash2 } from 'lucide-svelte';
	import { editorSettings, currentVideoPlayerTime } from '$lib/stores';
	import { speakerName } from '$lib/utils';
	import ClockInput from './ClockInput.svelte';
	import IconButton from './ui/IconButton.svelte';
	import Select from './ui/Select.svelte';

	export let segment;
	export let speakers; // {labels, next}: who can have said it, and the label of a new voice
	export let names; // the names given to the labels
	export let onChange; // (patch) => void
	export let onType; // (text) => void
	export let onInsert; // (offset) => void, 0 above and 1 below
	export let onSplit; // () => void
	export let onDelete; // () => void

	const FAST = 16; // characters per second that are hard to read

	$: length = segment.end - segment.start;
	$: speed = length > 0 ? Math.trunc(segment.text.length / length) : 0;
	$: playing = segment.start <= $currentVideoPlayerTime && $currentVideoPlayerTime < segment.end;

	const seek = (time) => ($currentVideoPlayerTime = time);
	const seekOnClick = (time) => $editorSettings.seekOnClick && seek(time);

	function setTime(patch) {
		onChange(patch);
		seek(Object.values(patch)[0]);
	}

	// As high as its text
	function grow(node) {
		const fit = () => {
			node.style.height = 'auto';
			node.style.height = `${node.scrollHeight + 2}px`;
		};
		const observer = new ResizeObserver(fit);
		observer.observe(node.parentElement);
		return { update: fit, destroy: () => observer.disconnect() };
	}

	// Tab goes from text to text.
	function onTab(e) {
		if (e.key !== 'Tab') return;
		const fields = [...document.querySelectorAll('[data-segment-text]')];
		const next = fields[fields.indexOf(e.currentTarget) + (e.shiftKey ? -1 : 1)];
		if (!next) return;
		e.preventDefault();
		next.focus();
	}
</script>

<li
	data-segment-row
	class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-2 border-t border-border px-4 py-4 transition-colors sm:grid-cols-[auto_minmax(0,1fr)_auto] {playing
		? 'bg-hit'
		: ''}"
>
	<div class="space-y-2">
		{#each [['start', 'editor.table.start'], ['end', 'editor.table.end']] as [key, label]}
			<div class="flex items-center">
				<ClockInput
					value={segment[key]}
					label={$_(label)}
					onFocus={() => seekOnClick(segment[key])}
					onChange={(seconds) => setTime({ [key]: seconds })}
				/>
				<IconButton
					size="sm"
					title={$_('editor.segment.setToCurrentTime')}
					on:click={() => onChange({ [key]: $currentVideoPlayerTime })}><Clock size={15} /></IconButton
				>
			</div>
		{/each}
	</div>

	<div class="min-w-0 space-y-2">
		<textarea
			data-segment-text
			rows="2"
			use:grow={segment.text}
			value={segment.text.trimStart()}
			aria-label={$_('editor.table.text')}
			on:input={(e) => onType(e.currentTarget.value)}
			on:keydown={onTab}
			on:focus={() => seekOnClick(segment.start)}
			class="block w-full resize-none overflow-hidden rounded-lg border border-edge bg-card px-3 py-2.5 leading-relaxed"
		/>
		<div class="flex flex-wrap items-center gap-x-4 gap-y-2">
			{#if speakers.labels.length}
				<Select
					class="min-w-[9rem]"
					aria-label={$_('editor.speaker')}
					value={segment.speaker ?? ''}
					on:change={(e) => onChange({ speaker: e.currentTarget.value })}
				>
					{#if !segment.speaker}<option value="">–</option>{/if}
					{#each speakers.labels as label (label)}
						<option value={label}>{speakerName(label, names)}</option>
					{/each}
					<option value={speakers.next}>
						{$_('editor.newSpeaker', { values: { name: speakerName(speakers.next, names) } })}
					</option>
				</Select>
			{/if}
			<span class="text-[0.9375rem] {speed > FAST ? 'font-semibold text-warn' : 'text-muted-foreground'}">
				{$_(speed > FAST ? 'editor.segment.tooFast' : 'editor.segment.pace', {
					values: { seconds: Math.round(length * 10) / 10, speed }
				})}
			</span>
		</div>
	</div>

	<div class="grid grid-cols-4 self-start max-sm:col-span-2 max-sm:justify-self-end sm:grid-cols-2">
		<IconButton size="sm" title={$_('editor.segment.insertAbove')} on:click={() => onInsert(0)}>
			<ArrowUpToLine size={16} />
		</IconButton>
		<IconButton size="sm" title={$_('editor.segment.insertBelow')} on:click={() => onInsert(1)}>
			<ArrowDownToLine size={16} />
		</IconButton>
		<IconButton size="sm" title={$_('editor.segment.split')} on:click={onSplit}>
			<Split size={16} />
		</IconButton>
		<IconButton size="sm" title={$_('common.delete')} on:click={onDelete}>
			<Trash2 size={16} />
		</IconButton>
	</div>
</li>
