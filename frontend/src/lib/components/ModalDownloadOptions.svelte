<script>
	import {
		downloadSRT,
		downloadTXT,
		downloadJSON,
		downloadVTT,
		downloadSpeakerTranscript,
		buildSpeakerTranscript,
		buildSummaryMarkdown,
		copyText,
		downloadSummary,
		hasSpeakers,
		CLIENT_API_HOST
	} from '$lib/utils';
	import toast from 'svelte-french-toast';
	import { _, locale } from 'svelte-i18n';
	import Modal from './ui/Modal.svelte';
	import Switch from './ui/Switch.svelte';
	import Spinner from './ui/Spinner.svelte';
	import { X } from 'lucide-svelte';
	import { getLanguageLabel } from '$lib/languages';
	import { recordingTitle } from '$lib/recordings';
	import Button from './ui/Button.svelte';
	import Chips from './ui/Chips.svelte';
	import IconButton from './ui/IconButton.svelte';

	export let open = false;
	export let tr;
	// A caller can suggest the format to start on — the reading view opens on the
	// speaker transcript, since that is what it shows on screen. Only a suggestion:
	// it is applied when the modal opens and the user can switch afterwards.
	export let preferredFormat = null;

	const BASE_FORMATS = ['txt', 'srt', 'vtt', 'json'];

	let subtitleFormat = 'srt';
	let language = 'original';
	let includeWords = false;
	let includeSpeakers = true;
	let dialogTimestamps = true;

	// Resolves the segments and text of the currently picked language. The original
	// transcription and every translation share the same shape, and a translation
	// inherits the speaker labels of the segments it was built from.
	function resolveSelection(transcription, lang) {
		if (!transcription) return { segments: [], text: '', title: 'subtitles' };

		const title = recordingTitle(transcription);
		const empty = { segments: [], text: '', title };

		if (lang == 'original') {
			return { ...empty, segments: transcription.result.segments ?? [], text: transcription.result.text ?? '' };
		}

		for (const translation of transcription.translations) {
			if (translation.targetLanguage == lang) {
				return { ...empty, segments: translation.result.segments ?? [], text: translation.result.text ?? '' };
			}
		}

		return empty;
	}

	$: selection = resolveSelection(tr, language);
	$: speakersAvailable = hasSpeakers(selection.segments);
	// The speaker transcript only exists for diarized runs, so it is offered
	// alongside the plain formats instead of replacing one of them.
	$: formats = [
		...(tr?.summary ? ['summary'] : []),
		...(speakersAvailable ? ['dialog'] : []),
		...BASE_FORMATS
	];
	$: if (!formats.includes(subtitleFormat)) subtitleFormat = 'txt';
	$: speakerLabelsApply = speakersAvailable && (subtitleFormat == 'srt' || subtitleFormat == 'vtt');

	const startWithOriginal = () => (language = 'original');
	$: if (open) startWithOriginal();

	let wasOpen = false;
	$: if (open !== wasOpen) {
		wasOpen = open;
		if (open && preferredFormat && formats.includes(preferredFormat)) subtitleFormat = preferredFormat;
	}

	function speakerOptions() {
		return {
			timestamps: dialogTimestamps,
			names: tr?.speakerNames,
			unknownLabel: $_('modals.download.unknownSpeaker')
		};
	}

	const summaryText = () =>
		buildSummaryMarkdown(tr.summary, selection.title, {
			actionItems: $_('reader.summary.actionItems'),
			decisions: $_('reader.summary.decisions'),
			topics: $_('reader.summary.topics'),
			openQuestions: $_('reader.summary.openQuestions')
		});

	function downloadSubtitle() {
		const { segments, text, title } = selection;

		if (subtitleFormat == 'summary') {
			downloadSummary(summaryText(), title);
			return;
		}

		if (subtitleFormat == 'dialog') {
			if (segments.length == 0) {
				toast.error($_('modals.download.toasts.noData'));
				return;
			}
			downloadSpeakerTranscript(segments, title, speakerOptions());
			return;
		}

		if (segments.length == 0 || text == '') {
			toast.error($_('modals.download.toasts.noData'));
			return;
		}

		if (subtitleFormat == 'srt') {
			downloadSRT(segments, title, includeSpeakers, tr.speakerNames);
		} else if (subtitleFormat == 'vtt') {
			downloadVTT(segments, title, includeSpeakers, tr.speakerNames);
		} else if (subtitleFormat == 'json') {
			downloadJSON(tr.result, title, includeWords);
		} else if (subtitleFormat == 'txt') {
			downloadTXT(text, title);
		}
	}

	function downloadMedia() {
		let link = document.createElement('a');
		link.href = `${CLIENT_API_HOST}/api/video/${tr.fileName}`;
		link.target = '_blank';
		const name = tr.fileName.split('_WHSHPR_')[1];
		link.download = /\.\w{2,4}$/.test(name) ? name : `${name}.mp4`;
		link.click();
	}

	async function copy() {
		// Copying follows the picked format, so the speaker transcript can be pasted
		// straight into a document instead of having to go through a file.
		let text = selection.text;
		if (subtitleFormat == 'summary') text = summaryText();
		if (subtitleFormat == 'dialog') text = buildSpeakerTranscript(selection.segments, speakerOptions());

		if (text == '') {
			toast.error($_('modals.download.toasts.noData'));
			return;
		}

		try {
			await copyText(text);
			toast.success($_('modals.download.toasts.copied'));
		} catch (err) {
			toast.error(err.message);
		}
	}

	$: languages = [
		{ value: 'original', label: getLanguageLabel(tr?.result?.language, $locale) },
		...(tr?.translations ?? []).map(({ targetLanguage }) => ({
			value: targetLanguage,
			label: getLanguageLabel(targetLanguage, $locale)
		}))
	];
</script>

<Modal bind:open size="md" label={$_('detail.export')} let:close>
	<div class="space-y-5 p-7">
		<div class="flex items-start justify-between gap-4">
			<div class="min-w-0">
				<h2 class="text-2xl font-bold tracking-tight">{$_('detail.export')}</h2>
				{#if tr}<p class="break-words text-muted-foreground">{recordingTitle(tr)}</p>{/if}
			</div>
			<IconButton title={$_('common.close')} on:click={close}><X size={18} /></IconButton>
		</div>

		{#if tr}
			<div class="space-y-1.5">
				<p class="text-sm font-semibold">{$_('modals.download.fileFormat')}</p>
				<Chips
					label={$_('modals.download.fileFormat')}
					bind:value={subtitleFormat}
					options={formats.map((f) => ({ value: f, label: $_(`modals.download.formats.${f}`) }))}
				/>
			</div>

			{#if languages.length > 1 && subtitleFormat !== 'summary'}
				<div class="space-y-1.5">
					<p class="text-sm font-semibold">{$_('modals.download.textLanguage')}</p>
					<Chips label={$_('modals.download.textLanguage')} bind:value={language} options={languages} />
				</div>
			{/if}

			{#if subtitleFormat === 'json'}
				<Switch bind:checked={includeWords} label={$_('modals.download.includeWords')} />
			{:else if subtitleFormat === 'dialog'}
				<Switch bind:checked={dialogTimestamps} label={$_('modals.download.includeTimestamps')} />
			{:else if speakerLabelsApply}
				<Switch bind:checked={includeSpeakers} label={$_('modals.download.includeSpeakers')} />
			{/if}

			<div class="flex flex-wrap justify-end gap-2.5">
				<Button variant="ghost" class="mr-auto !px-0" on:click={downloadMedia}>
					{$_('modals.download.media')}
				</Button>
				{#if ['summary', 'dialog', 'txt'].includes(subtitleFormat)}
					<Button variant="secondary" on:click={copy}>{$_('modals.download.copy')}</Button>
				{/if}
				<Button on:click={downloadSubtitle}>{$_('modals.download.file')}</Button>
			</div>
		{:else}
			<div class="flex justify-center py-12 text-muted-foreground"><Spinner size={28} /></div>
		{/if}
	</div>
</Modal>
