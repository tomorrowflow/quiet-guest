<script>
	import { tick } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { formatPosition } from '$lib/dates';
	import {
		saveSegmentSpeakers,
		speakerLabels,
		nextSpeakerLabel,
		speakerName,
		
	} from '$lib/utils';
	import { currentVideoPlayerTime } from '$lib/stores';
	import Modal from './ui/Modal.svelte';
	import Button from './ui/Button.svelte';
	import IconButton from './ui/IconButton.svelte';
	import MediaStatus from './MediaStatus.svelte';
	import Spinner from './ui/Spinner.svelte';
	import { isWaitingForAudio } from '$lib/resilientMedia';
	import { Pause, Play, X } from 'lucide-svelte';

	export let open = false;
	export let tr; // full transcription
	export let segments = []; // the segments being read (original or a translation)
	export let indices = []; // positions of the paragraph's segments in `segments`
	export let onListen = null; // (time) => void
	export let onTogglePlay = null; // () => void, pauses or resumes the recording
	export let paused = true; // whether the recording is currently paused
	export let mediaStatus = null; // see resilientMedia
	export let onSaved = null; // (transcription) => void

	// Diarization judged these sentences as one paragraph; each can be given its own
	// speaker here. Speakers are always the labels of the original transcription,
	// which translations share segment by segment.
	let drafts = {};
	let saving = false;
	// Set once a sentence was played from here; until then the playhead belongs to
	// the page behind the dialog and highlighting a row would be noise.
	let listened = false;
	let rowElements = {};

	$: names = tr?.speakerNames;
	$: original = tr?.result?.segments ?? [];
	$: labels = speakerLabels(original);
	$: newLabel = nextSpeakerLabel(original);
	$: rows = indices.map((index) => ({ index, segment: segments[index] })).filter((row) => row.segment);

	let wasOpen = false;
	$: if (open !== wasOpen) {
		wasOpen = open;
		if (open) {
			drafts = Object.fromEntries(rows.map((row) => [row.index, row.segment.speaker ?? '']));
		} else {
			// Don't leave the meeting playing once the dialog is gone.
			if (listened && !paused) onTogglePlay?.();
			listened = false;
		}
	}

	// The row under the playhead: from its start until the next row starts, so the
	// highlight doesn't flicker off in the pauses between sentences.
	$: playingRow = listened ? rowAt($currentVideoPlayerTime) : null;
	function rowAt(time) {
		for (let i = rows.length - 1; i >= 0; i--) {
			const { segment } = rows[i];
			if (time >= segment.start) {
				return i === rows.length - 1 && time > (segment.end ?? Infinity) ? null : rows[i].index;
			}
		}
		return null;
	}

	$: if (playingRow !== null && !paused) followRow(playingRow);
	async function followRow(index) {
		await tick();
		rowElements[index]?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
	}

	function toggleRow(row) {
		if (playingRow === row.index && onTogglePlay) {
			onTogglePlay();
			return;
		}
		listened = true;
		endReached = false;
		onListen(row.segment.start);
	}

	// Playback started here stops where the shown sentences end instead of running
	// on into the rest of the meeting. The flag keeps the pause from firing twice
	// before `paused` catches up, which would toggle playback back on.
	let endReached = false;
	$: lastEnd = rows.at(-1)?.segment.end;
	$: if (listened && !paused && !endReached && lastEnd != null && $currentVideoPlayerTime >= lastEnd) {
		endReached = true;
		onTogglePlay?.();
	}

	$: changes = rows
		.filter((row) => drafts[row.index] && drafts[row.index] !== (row.segment.speaker ?? ''))
		.map((row) => ({ index: row.index, start: row.segment.start, speaker: drafts[row.index] }));

	async function save() {
		if (saving || !changes.length) return;
		saving = true;
		try {
			const updated = await saveSegmentSpeakers(tr.id, changes);
			onSaved?.(updated);
			toast.success($_('modals.segmentSpeakers.toasts.success'));
			open = false;
		} catch (error) {
			console.error('Error correcting speakers:', error);
			toast.error(
				String(error).includes('409')
					? $_('modals.segmentSpeakers.toasts.conflict')
					: $_('modals.segmentSpeakers.toasts.error')
			);
		} finally {
			saving = false;
		}
	}
</script>

<Modal bind:open size="lg" label={$_('modals.segmentSpeakers.title')} let:close>
	<div class="p-7">
		<div class="flex items-start justify-between gap-4">
			<h2 class="text-2xl font-bold tracking-tight">{$_('modals.segmentSpeakers.title')}</h2>
			<IconButton title={$_('common.close')} on:click={close}><X size={18} /></IconButton>
		</div>
		<p class="mb-3 mt-2 text-muted-foreground">{$_('modals.segmentSpeakers.hint')}</p>
		{#if onListen}<MediaStatus status={mediaStatus} class="mb-4" />{/if}

		<form class="space-y-2" on:submit|preventDefault={save}>
			{#each rows as row (row.index)}
				{@const changed = !!drafts[row.index] && drafts[row.index] !== (row.segment.speaker ?? '')}
				{@const isPlaying = playingRow === row.index}
				<div
					bind:this={rowElements[row.index]}
					class="flex flex-col gap-2 rounded-lg p-3 transition-colors sm:flex-row sm:items-start {isPlaying ? 'bg-hit' : 'bg-background'}"
				>
					<div class="flex min-w-0 flex-1 items-start gap-2">
						{#if onListen}
							{@const showPause = isPlaying && !paused}
							<button
								type="button"
								title={showPause ? $_('modals.speakers.pause') : $_('modals.segmentSpeakers.listen')}
								aria-label={showPause ? $_('modals.speakers.pause') : $_('modals.segmentSpeakers.listen')}
								aria-pressed={showPause}
								on:click={() => toggleRow(row)}
								class="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-full transition-colors {showPause
									? 'bg-primary text-primary-foreground hover:bg-primary/90'
									: 'bg-muted text-foreground hover:bg-secondary'}"
							>
								{#if isPlaying && !paused && isWaitingForAudio(mediaStatus)}
									<Spinner size={15} />
								{:else if showPause}
									<Pause size={15} />
								{:else}
									<Play size={15} />
								{/if}
							</button>
						{/if}
						<p class="min-w-0 text-[0.9375rem] text-foreground">
							<span class="mr-1 tabular-nums text-sm text-muted-foreground">{formatPosition(row.segment.start)}</span>
							{row.segment.text.trim()}
						</p>
					</div>
					<div class="flex shrink-0 flex-col items-end gap-1">
						<select
							bind:value={drafts[row.index]}
							aria-label={$_('modals.segmentSpeakers.speakerFor', { values: { time: formatPosition(row.segment.start) } })}
							class="min-h-11 rounded-lg border border-edge bg-card px-3 text-[0.9375rem] text-foreground"
						>
							{#each labels as label (label)}
								<option value={label}>{speakerName(label, names)}</option>
							{/each}
							<option value={newLabel}>{$_('modals.segmentSpeakers.newSpeaker', { values: { name: speakerName(newLabel) } })}</option>
						</select>
						{#if changed && row.segment.speaker}
							<span class="text-sm line-through opacity-70 text-muted-foreground">
								{speakerName(row.segment.speaker, names)}
							</span>
						{/if}
					</div>
				</div>
			{/each}

			<div class="flex items-center justify-end gap-2 pt-3">
				<Button variant="secondary" on:click={close}>{$_('common.cancel')}</Button>
				<Button type="submit" disabled={!changes.length || saving}>{$_('common.save')}</Button>
			</div>
		</form>
	</div>
</Modal>
