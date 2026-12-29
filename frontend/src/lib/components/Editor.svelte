<script>
	import { onDestroy, onMount, tick } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _, locale } from 'svelte-i18n';
	import { LocateFixed, Undo2 } from 'lucide-svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { ask } from '$lib/confirm';
	import { getLanguageLabel } from '$lib/languages';
	import { STATUS } from '$lib/recordings';
	import { isWaitingForAudio, resilientMedia } from '$lib/resilientMedia';
	import { currentTranscription, currentVideoPlayerTime, editorDirty, editorSettings } from '$lib/stores';
	import { CLIENT_API_HOST, nextSpeakerLabel, speakerLabels } from '$lib/utils';
	import { whenVisible } from '$lib/whenVisible';
	import DetailHeader from './DetailHeader.svelte';
	import EditorSegment from './EditorSegment.svelte';
	import PlayerBar from './PlayerBar.svelte';
	import Button from './ui/Button.svelte';
	import IconButton from './ui/IconButton.svelte';
	import Select from './ui/Select.svelte';
	import Spinner from './ui/Spinner.svelte';
	import Switch from './ui/Switch.svelte';

	const PER_PAGE = 20;
	const TYPING_PAUSE = 800; // ms; what is typed without a longer pause is undone together
	const MAX_STEPS = 100;
	const SEEK_TOLERANCE = 0.1; // seconds
	const STEP = 10; // seconds, for the keys F7 and F9
	const AUDIO_FILE =
		/\.(mp3|m4a|m4b|wav|aac|ogg|oga|flac|aiff?|wma|alac|opus|amr|pcm|mka|wv|ape|au|ra|ac3|dts|midi?|mpa|mpc|spx|tta|voc|caf|gsm|tak)$/i;

	let language = 'original';
	let rowsToShow = PER_PAGE;

	$: result = resultOf($currentTranscription, language);
	$: segments = result?.segments ?? [];
	$: speakers = {
		labels: speakerLabels($currentTranscription.result?.segments),
		next: nextSpeakerLabel($currentTranscription.result?.segments ?? [])
	};

	const resultOf = (tr, language) =>
		language === 'original'
			? tr.result
			: tr.translations.find((t) => t.targetLanguage === language)?.result;

	// --- Changing and undoing -------------------------------------------------
	// Each step holds the segments of all languages. Segments are replaced and never
	// changed in place, so the steps share those that stay the same.
	let steps = [snapshot()];
	let saved = steps[0];
	let typing = null; // timer: something was typed that is not a step yet
	let saving = false;

	$: dirty = steps[steps.length - 1] !== saved || typing !== null;
	$: $editorDirty = dirty;

	function snapshot() {
		const { result, translations } = $currentTranscription;
		const all = new Map([['original', result?.segments ?? []]]);
		for (const t of translations) all.set(t.targetLanguage, t.result.segments);
		return all;
	}

	function show(all) {
		const text = (list) => list.map((s) => s.text).join(' ').replace(/\s+/g, ' ');
		const put = (result, list) =>
			!list || list === result.segments ? result : { ...result, segments: list, text: text(list) };
		$currentTranscription = {
			...$currentTranscription,
			result: put($currentTranscription.result, all.get('original')),
			translations: $currentTranscription.translations.map((t) => ({
				...t,
				result: put(t.result, all.get(t.targetLanguage))
			}))
		};
	}

	function commit() {
		clearTimeout(typing);
		typing = null;
		steps = [...steps, snapshot()].slice(-MAX_STEPS);
	}

	const setSegments = (list) => show(new Map([[language, list]]));

	function change(list) {
		if (typing) commit();
		setSegments(list);
		commit();
	}

	const patched = (index, patch) => segments.map((s, i) => (i === index ? { ...s, ...patch } : s));

	function type(index, text) {
		setSegments(patched(index, { text }));
		clearTimeout(typing);
		typing = setTimeout(commit, TYPING_PAUSE);
	}

	function undo() {
		if (typing) commit();
		if (steps.length < 2) return;
		steps = steps.slice(0, -1);
		show(steps[steps.length - 1]);
	}

	const newId = () => String(Date.now());

	// Fills the gap to the neighbour, if there is one.
	function insert(at) {
		const before = segments[at - 1];
		const after = segments[at];
		const start = before ? before.end : 0;
		const added = {
			id: newId(),
			start,
			end: Math.max(start, after ? after.start : start + 2),
			text: '',
			words: []
		};
		const speaker = (before ?? after)?.speaker;
		if (speaker) added.speaker = speaker;
		change([...segments.slice(0, at), added, ...segments.slice(at)]);
	}

	function split(index) {
		const segment = segments[index];
		const words = segment.text.trim().split(/\s+/);
		const half = Math.ceil(words.length / 2);
		const middle = (segment.start + segment.end) / 2;
		const { corrections, ...rest } = segment;
		change([
			...segments.slice(0, index),
			{
				...rest,
				end: middle,
				text: words.slice(0, half).join(' '),
				words: (segment.words ?? []).filter((w) => w.start < middle)
			},
			{
				...rest,
				id: newId(),
				start: middle,
				text: words.slice(half).join(' '),
				words: (segment.words ?? []).filter((w) => w.start >= middle)
			},
			...segments.slice(index + 1)
		]);
	}

	// --- Saving ---------------------------------------------------------------
	// Returns whether everything is saved.
	async function save(quietly = false) {
		if (saving) return false;
		if (typing) commit();
		if (!dirty) return true;
		const step = steps[steps.length - 1];
		saving = true;
		try {
			const res = await fetch(`${CLIENT_API_HOST}/api/transcriptions`, {
				method: 'PATCH',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify($currentTranscription)
			});
			if (!res.ok && res.status !== 304) throw new Error(`Error: ${res.status}`);
			saved = step;
			if (res.ok) {
				const { summary } = await res.json(); // may be outdated now
				if (summary) $currentTranscription.summary = summary;
			}
			if (!quietly) toast.success($_('editor.toasts.saved'));
			return true;
		} catch (err) {
			console.error('Could not save:', err);
			toast.error($_('editor.toasts.saveError'));
			return false;
		} finally {
			saving = false;
		}
	}

	let autosave;
	$: {
		clearInterval(autosave);
		if ($editorSettings.autosave) {
			autosave = setInterval(() => dirty && save(true), $editorSettings.autosaveInterval);
		}
	}

	// Asks what to do with unsaved changes. Returns whether they are out of the way.
	async function settle() {
		if (typing) commit();
		await tick();
		if (!dirty) return true;
		const answer = await ask({
			title: $_('editor.leave.title'),
			text: $_('editor.leave.text'),
			yes: $_('common.save'),
			no: $_('editor.leave.discard')
		});
		if (answer === 'yes') return save(true);
		if (answer !== 'no') return false;
		show(saved);
		steps = [saved];
		await tick();
		return true;
	}

	beforeNavigate(async ({ cancel, to, willUnload }) => {
		if (!$editorDirty) return;
		cancel(); // the browser asks by itself when the page is closed
		if (willUnload || !to) return;
		if (await settle()) {
			await tick();
			goto(to.url);
		}
	});

	onDestroy(() => {
		clearInterval(autosave);
		clearTimeout(typing);
		$editorDirty = false;
	});

	// --- Player ---------------------------------------------------------------
	let media;
	let canPlay = false;
	let paused = true;
	let duration = 0;
	let reloading = false; // the source is being swapped; the time reads 0 meanwhile
	let mediaStatus = null;
	let mediaError = '';
	let playerHeight = 0;
	let hideVideo = false;
	let videoFailed = false;

	$: fileName = $currentTranscription.fileName;
	$: mediaSrc = `${CLIENT_API_HOST}/api/video/${encodeURIComponent(fileName)}`;
	$: hasVideo = !AUDIO_FILE.test(fileName) && !videoFailed;
	$: showVideo = hasVideo && !hideVideo;
	$: caption = segments.find((s) => s.start <= $currentVideoPlayerTime && $currentVideoPlayerTime < s.end);

	$: if (
		canPlay &&
		!reloading &&
		media &&
		Math.abs(media.currentTime - $currentVideoPlayerTime) > SEEK_TOLERANCE
	) {
		media.currentTime = $currentVideoPlayerTime;
	}

	const seek = (time) => ($currentVideoPlayerTime = time);

	function togglePlay() {
		if (!media || mediaError) return;
		if (!media.paused) media.pause();
		// A source that failed to load is retried by resilientMedia, which goes on playing
		// once it is back; only its `fatalerror` is shown.
		else media.play()?.catch((err) => console.warn('Playback deferred:', err));
	}

	function onLoaded() {
		canPlay = true;
		duration = media.duration;
		// Without a picture there is nothing to show.
		if (hasVideo && media.videoWidth === 0) hideVideo = true;
	}

	function onMediaError() {
		canPlay = false;
		reloading = false;
		paused = true;
		// What cannot be played as a video may still work as sound.
		if (hasVideo) videoFailed = true;
		else mediaError = $_('reader.mediaError');
	}

	async function goToPlaying() {
		const time = $currentVideoPlayerTime;
		let index = segments.findIndex((s) => s.end > time);
		if (index < 0) index = segments.length - 1;
		if (index >= rowsToShow) rowsToShow = index + PER_PAGE;
		await tick();
		document
			.querySelectorAll('[data-segment-row]')
			[index]?.scrollIntoView({ behavior: 'smooth', block: 'center' });
	}

	function onKeydown(e) {
		const command = e.ctrlKey || e.metaKey;
		const actions = {
			F7: () => seek(Math.max(0, $currentVideoPlayerTime - STEP)),
			F8: togglePlay,
			F9: () => seek(Math.min(duration || Infinity, $currentVideoPlayerTime + STEP)),
			...(command && !e.shiftKey && { s: () => save(), z: undo })
		};
		const action = actions[e.key];
		if (!action) return;
		e.preventDefault();
		action();
	}

	onMount(() => {
		// Coming from a passage in the reading view
		if ($currentVideoPlayerTime > 0) goToPlaying();
	});

	const mediaEvents = (node) => {
		const listen = {
			timeupdate: () => !reloading && ($currentVideoPlayerTime = node.currentTime),
			canplay: () => (canPlay = true),
			loadedmetadata: onLoaded,
			play: () => (paused = false),
			pause: () => (paused = true),
			fatalerror: onMediaError,
			reloading: (e) => (reloading = e.detail),
			mediastatus: (e) => (mediaStatus = e.detail)
		};
		for (const [name, handler] of Object.entries(listen)) node.addEventListener(name, handler);
	};
</script>

<svelte:window on:keydown={onKeydown} />

<div class="max-w-6xl space-y-5" style="padding-bottom: {playerHeight + 24}px">
	<DetailHeader tr={$currentTranscription} editing guard={settle} />

	{#if $currentTranscription.status < STATUS.done}
		<p class="flex items-center gap-3 py-12 text-muted-foreground" role="status">
			{#if $currentTranscription.status >= 0}<Spinner size={22} />{/if}
			{$_($currentTranscription.status < 0 ? 'recordings.state.failed' : 'reader.waiting')}
		</p>
	{:else}
		<div class="sticky top-0 z-10 flex flex-wrap items-center gap-x-5 gap-y-2 bg-background py-2.5">
			<div class="flex items-center gap-2.5">
				<Button variant="secondary" disabled={steps.length < 2 && !typing} on:click={undo}>
					<Undo2 size={17} />
					{$_('editor.undo')}
				</Button>
				<Button disabled={!dirty || saving} on:click={() => save()}>{$_('common.save')}</Button>
				<span class="font-semibold {dirty ? 'text-warn' : 'text-muted-foreground'}" role="status">
					{$_(dirty ? 'editor.unsaved' : steps.length > 1 ? 'editor.toasts.saved' : 'editor.unchanged')}
				</span>
			</div>
			<div class="flex flex-wrap items-center gap-x-5 gap-y-2 sm:ml-auto">
				<Switch bind:checked={$editorSettings.autosave} label={$_('editor.settings.autosave')} />
				<Switch bind:checked={$editorSettings.seekOnClick} label={$_('editor.settings.seekOnClick')} />
				{#if $currentTranscription.translations.length > 0}
					<Select bind:value={language} aria-label={$_('reader.language')} class="min-w-[7.5rem]">
						<option value="original">
							{getLanguageLabel($currentTranscription.result.language, $locale)}
						</option>
						{#each $currentTranscription.translations as { targetLanguage } (targetLanguage)}
							<option value={targetLanguage}>{getLanguageLabel(targetLanguage, $locale)}</option>
						{/each}
					</Select>
				{/if}
			</div>
		</div>

		<div class="grid gap-6 {showVideo ? 'lg:grid-cols-[minmax(0,1fr)_20rem]' : ''}">
			<div class="min-w-0 self-start max-lg:order-last">
				<ul class="overflow-hidden rounded-xl bg-card [&>li:first-child]:border-t-0">
					{#each segments.slice(0, rowsToShow) as segment, index (segment.id)}
						<EditorSegment
							{segment}
							{speakers}
							names={$currentTranscription.speakerNames}
							onChange={(patch) => change(patched(index, patch))}
							onType={(text) => type(index, text)}
							onInsert={(offset) => insert(index + offset)}
							onSplit={() => split(index)}
							onDelete={() => change(segments.filter((_s, i) => i !== index))}
						/>
					{:else}
						<li class="p-5 text-muted-foreground">
							<p class="mb-3">{$_('reader.empty')}</p>
							<Button variant="secondary" on:click={() => insert(0)}>{$_('editor.addFirst')}</Button>
						</li>
					{/each}
				</ul>
				{#if rowsToShow < segments.length}
					{#key rowsToShow}
						<div use:whenVisible={() => (rowsToShow += PER_PAGE)} class="h-6" />
					{/key}
				{/if}
			</div>

			{#if hasVideo}
				<div class="space-y-2.5 self-start lg:sticky lg:top-20 {showVideo ? '' : 'hidden'}">
					<div class="relative overflow-hidden rounded-xl bg-black">
						<!-- svelte-ignore a11y-media-has-caption -->
						<video
							bind:this={media}
							use:mediaEvents
							use:resilientMedia={mediaSrc}
							on:click={togglePlay}
							playsinline
							class="max-h-[40vh] w-full"
						/>
						{#if caption?.text}
							<p
								class="pointer-events-none absolute inset-x-3 bottom-3 rounded bg-black/80 px-2.5 py-1.5 text-center text-white"
							>
								{caption.text}
							</p>
						{/if}
					</div>
					<Button variant="secondary" class="w-full" on:click={() => (hideVideo = true)}>
						{$_('editor.hideVideo')}
					</Button>
				</div>
			{:else}
				<!-- No `type` hint: a wrong one makes the browser skip the source. -->
				<audio bind:this={media} use:mediaEvents use:resilientMedia={mediaSrc} class="hidden" />
			{/if}
		</div>

		<PlayerBar
			bind:height={playerHeight}
			{paused}
			waiting={!canPlay || reloading || (!paused && isWaitingForAudio(mediaStatus))}
			time={$currentVideoPlayerTime}
			{duration}
			error={mediaError}
			status={mediaStatus}
			onToggle={togglePlay}
			onSeek={seek}
			onRate={(rate) => (media.playbackRate = rate)}
		>
			{#if hasVideo && !showVideo && media?.videoWidth}
				<Button variant="ghost" class="!px-2" on:click={() => (hideVideo = false)}>
					{$_('editor.showVideo')}
				</Button>
			{/if}
			<IconButton title={$_('editor.goToCurrentSegment')} on:click={goToPlaying}>
				<LocateFixed size={18} />
			</IconButton>
		</PlayerBar>
	{/if}
</div>
