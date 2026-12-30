<script>
	import { tick } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { formatPosition } from '$lib/dates';
	import { saveSpeakerNames, mergeSpeakers, speakerName } from '$lib/utils';
	import { sameName, voiceRequest } from '$lib/voices';
	import Modal from './ui/Modal.svelte';
	import Button from './ui/Button.svelte';
	import IconButton from './ui/IconButton.svelte';
	import MediaStatus from './MediaStatus.svelte';
	import Spinner from './ui/Spinner.svelte';
	import { isWaitingForAudio } from '$lib/resilientMedia';
	import { Pause, Play, X } from 'lucide-svelte';

	export let open = false;
	export let tr; // full transcription, with result.segments and speakerNames
	export let focusLabel = null; // raw label whose input gets the focus on open
	export let onListen = null; // (time) => void, plays the recording from `time`
	export let onTogglePlay = null; // () => void, pauses or resumes the recording
	export let paused = true; // whether the recording is currently paused
	export let mediaStatus = null; // see resilientMedia
	export let onSaved = null; // (transcription) => void

	// Names are always edited on the raw diarization labels, never on the merged
	// speakers: that keeps a merge reversible, by giving a label its own name again.
	let drafts = {};
	let saving = false;
	let knownNames = []; // proposed while typing, so that a person is always spelled the same
	let listening = null; // label whose voice sample was started last

	// Joining is permanent (segments are relabelled), so picking a target only asks;
	// the join happens once the row's confirmation is accepted.
	let join = null; // { from, into } awaiting confirmation
	let joining = false;

	function askJoin(from, into) {
		join = into ? { from, into } : null;
	}

	async function confirmJoin() {
		if (!join || joining) return;
		joining = true;
		const { from, into } = join;
		try {
			const updated = await mergeSpeakers(tr.id, [from], into);
			// Keep unsaved names typed for the other speakers; the joined one is gone.
			const { [from]: _gone, ...rest } = drafts;
			drafts = rest;
			if (listening === from) listening = null;
			onSaved?.(updated);
			toast.success($_('modals.speakers.join.toasts.success', { values: { from: displayName(from), into: displayName(into) } }));
		} catch (error) {
			console.error('Error joining speakers:', error);
			toast.error($_('modals.speakers.join.toasts.error'));
		} finally {
			joining = false;
			join = null;
		}
	}

	// What the user currently calls a speaker: a typed name, else the default.
	const displayName = (label) => speakerName(label, draftNames);

	// The sample button mirrors the player: the sample being heard shows pause, and
	// the same button resumes it. Any other sample starts from its own sentence.
	function toggleSample(speaker) {
		if (listening === speaker.label && onTogglePlay) {
			onTogglePlay();
			return;
		}
		listening = speaker.label;
		onListen(speaker.sample.start);
	}

	$: speakers = collectSpeakers(tr?.result?.segments ?? []);

	// One entry per diarization label, in order of first appearance, with how much
	// that voice speaks and its longest sentence as a sample to recognise it by.
	function collectSpeakers(segments) {
		const byLabel = new Map();
		for (const segment of segments) {
			if (!segment.speaker) continue;
			let entry = byLabel.get(segment.speaker);
			if (!entry) {
				entry = { label: segment.speaker, seconds: 0, segments: 0, sample: null };
				byLabel.set(segment.speaker, entry);
			}
			entry.seconds += Math.max(0, segment.end - segment.start);
			entry.segments += 1;
			const text = (segment.text ?? '').trim();
			if (!entry.sample || text.length > entry.sample.text.length) {
				entry.sample = { text, start: segment.start };
			}
		}
		return [...byLabel.values()];
	}

	let wasOpen = false;
	$: if (open !== wasOpen) {
		wasOpen = open;
		if (open) {
			reset();
		} else {
			// A sample is only for recognising a voice; don't leave the meeting playing
			// once the dialog is gone.
			if (listening && !paused) onTogglePlay?.();
			listening = null;
		}
	}

	async function reset() {
		drafts = Object.fromEntries(speakers.map((s) => [s.label, tr?.speakerNames?.[s.label] ?? tr?.suggestedNames?.[s.label] ?? '']));
		voiceRequest()
			.then(({ enabled, voices }) => (knownNames = enabled ? voices.map((voice) => voice.name) : []))
			.catch((err) => console.warn('Could not load the known voices:', err));
		await tick();
		const target = focusLabel ?? speakers[0]?.label;
		document.getElementById(inputId(target))?.focus();
	}

	// Names taken from the recorded meeting are only proposals until they are saved.
	$: hasSuggestions = speakers.some((s) => !tr?.speakerNames?.[s.label] && tr?.suggestedNames?.[s.label]);

	// What the voice says about the name in the field: null, 'recognized' while the proposed
	// name is not saved yet, or 'different' if the voice is that of somebody else.
	function voiceNote(label, draft) {
		const heard = tr?.voiceNames?.[label];
		if (!heard) return null;
		if (!sameName(heard, draft)) return 'different';
		return tr.speakerNames?.[label] ? null : 'recognized';
	}

	const inputId = (label) => `speaker-name-${label}`;

	function formatDuration(seconds) {
		const minutes = Math.floor(seconds / 60);
		return minutes > 0 ? `${minutes}m ${Math.round(seconds % 60)}s` : `${Math.round(seconds)}s`;
	}

	// Live preview of what a label will be called and coloured once saved, so a
	// merge is visible before committing to it.
	$: draftNames = Object.fromEntries(
		Object.entries(drafts).filter(([, name]) => name.trim() !== '')
	);
	$: mergedCount = new Set(speakers.map((s) => speakerName(s.label, draftNames))).size;
	$: changed = speakers.some((s) => (drafts[s.label] ?? '').trim() !== (tr?.speakerNames?.[s.label] ?? ''));
	async function save() {
		if (saving || !changed) return;
		saving = true;
		try {
			const updated = await saveSpeakerNames(tr.id, draftNames);
			onSaved?.(updated);
			toast.success($_('modals.speakers.toasts.success'));
			open = false;
		} catch (error) {
			console.error('Error saving speaker names:', error);
			toast.error($_('modals.speakers.toasts.error'));
		} finally {
			saving = false;
		}
	}
</script>

<Modal bind:open size="lg" label={$_('modals.speakers.title')} let:close>
	<div class="p-7">
		<div class="flex items-start justify-between gap-4">
			<h2 class="text-2xl font-bold tracking-tight">{$_('modals.speakers.title')}</h2>
			<IconButton title={$_('common.close')} on:click={close}><X size={18} /></IconButton>
		</div>
		<p class="mb-3 mt-2 text-muted-foreground">{$_('modals.speakers.hint')}</p>
		{#if onListen}<MediaStatus status={mediaStatus} class="mb-4" />{/if}

		<form class="space-y-2.5" on:submit|preventDefault={save}>
			<datalist id="known-names">
				{#each knownNames as name}<option value={name} />{/each}
			</datalist>
			{#if hasSuggestions}
				<p class="rounded-lg border border-warn bg-transparent px-3 py-2 text-sm text-foreground">
					{$_('meetings.suggested')}
				</p>
			{/if}
			{#each speakers as speaker (speaker.label)}
				<div class="border-t border-border py-4">
					<div class="flex flex-wrap items-center gap-2.5">
						<label
							for={inputId(speaker.label)}
							class="w-24 shrink-0 text-[0.9375rem] font-semibold text-foreground"
						>
							{speakerName(speaker.label)}
						</label>
						<input
							id={inputId(speaker.label)}
							type="text"
							maxlength="80"
							list="known-names"
							autocomplete="off"
							aria-describedby="{inputId(speaker.label)}-voice"
							bind:value={drafts[speaker.label]}
							placeholder={speakerName(speaker.label)}
							class="min-h-11 min-w-[10rem] flex-1 rounded-lg border border-edge bg-card px-3 text-[0.9375rem] placeholder:text-muted-foreground"
						/>
						<span class="shrink-0 text-sm tabular-nums text-muted-foreground">
							{$_('modals.speakers.stats', {
								values: { duration: formatDuration(speaker.seconds), count: speaker.segments }
							})}
						</span>
						{#if speakers.length > 1}
							<label class="relative shrink-0" title={$_('modals.speakers.join.label')}>
								<span class="sr-only">{$_('modals.speakers.join.label')}</span>
								<select
									value={join?.from === speaker.label ? join.into : ''}
									disabled={joining}
									on:change={(e) => askJoin(speaker.label, e.currentTarget.value)}
									class="min-h-11 appearance-none rounded-lg border border-edge bg-card px-3 text-[0.9375rem] text-foreground "
								>
									<option value="">{$_('modals.speakers.join.placeholder')}</option>
									{#each speakers.filter((other) => other.label !== speaker.label) as other (other.label)}
										<option value={other.label}>{displayName(other.label)}</option>
									{/each}
								</select>
							</label>
						{/if}
					</div>
					<p id="{inputId(speaker.label)}-voice" class="text-sm sm:pl-[6.6rem]" aria-live="polite">
						{#if voiceNote(speaker.label, drafts[speaker.label]) === 'recognized'}
							<span class="mt-1.5 block text-muted-foreground">{$_('voices.recognized')}</span>
						{:else if voiceNote(speaker.label, drafts[speaker.label]) === 'different'}
							<span class="mt-1.5 block text-warn">
								{$_('voices.soundsLike', { values: { name: tr.voiceNames[speaker.label] } })}
							</span>
						{/if}
					</p>
					{#if join?.from === speaker.label}
						<div
							class="mt-2.5 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-warn bg-transparent px-3 py-2"
							role="alert"
						>
							<p class="text-sm text-foreground">
								{$_('modals.speakers.join.confirm', {
									values: { from: displayName(join.from), into: displayName(join.into), count: speaker.segments }
								})}
							</p>
							<div class="flex shrink-0 items-center gap-2">
								<Button variant="secondary" on:click={() => (join = null)} disabled={joining}>
									{$_('common.cancel')}
								</Button>
								<Button on:click={confirmJoin} disabled={joining}>
									{$_('modals.speakers.join.action')}
								</Button>
							</div>
						</div>
					{/if}
					{#if speaker.sample?.text}
						<div class="mt-2 flex items-start gap-2 pl-[6.6rem] max-sm:pl-0">
							{#if onListen}
								{@const playing = listening === speaker.label && !paused}
								<button
									type="button"
									title={playing ? $_('modals.speakers.pause') : $_('modals.speakers.listen')}
									aria-label={playing ? $_('modals.speakers.pause') : $_('modals.speakers.listen')}
									aria-pressed={playing}
									on:click={() => toggleSample(speaker)}
									class="flex h-9 w-9 shrink-0 items-center justify-center rounded-full transition-colors {playing
										? 'bg-primary text-primary-foreground hover:bg-primary/90'
										: 'bg-muted text-foreground hover:bg-secondary'}"
								>
									{#if listening === speaker.label && isWaitingForAudio(mediaStatus)}<Spinner size={15} />{:else if playing}<Pause size={15} />{:else}<Play size={15} />{/if}
								</button>
							{/if}
							<p class="line-clamp-2 text-sm text-muted-foreground">
								<span class="tabular-nums text-sm">{formatPosition(speaker.sample.start)}</span>
								„{speaker.sample.text}“
							</p>
						</div>
					{/if}
				</div>
			{/each}

			<div class="flex items-center justify-between gap-2 pt-3">
				<span class="text-sm text-muted-foreground">
					{#if mergedCount < speakers.length}
						{$_('modals.speakers.merged', { values: { from: speakers.length, to: mergedCount } })}
					{/if}
				</span>
				<div class="flex items-center gap-2">
					<Button variant="secondary" on:click={close}>{$_('common.cancel')}</Button>
					<Button type="submit" disabled={!changed || saving}>{$_('modals.speakers.save')}</Button>
				</div>
			</div>
		</form>
	</div>
</Modal>
