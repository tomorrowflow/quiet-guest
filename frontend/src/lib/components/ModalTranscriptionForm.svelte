<script>
	import { validateURL, CLIENT_API_HOST } from '$lib/utils.js';
	import { DEVICE, loadDefaults } from '$lib/defaults';
	import { getLanguageLabel } from '$lib/languages';
	import { env } from '$env/dynamic/public';
	import { DEFAULT_MODEL, MODEL_GROUPS, isEnglishOnly, isParakeet, languagesFor, modelLabel } from '$lib/models';
	import { uploadProgress } from '$lib/stores';
	import { _, locale } from 'svelte-i18n';
	import toast from 'svelte-french-toast';
	import Modal from './ui/Modal.svelte';
	import Button from './ui/Button.svelte';
	import IconButton from './ui/IconButton.svelte';
	import Input from './ui/Input.svelte';
	import Textarea from './ui/Textarea.svelte';
	import Select from './ui/Select.svelte';
	import Switch from './ui/Switch.svelte';
	import { X } from 'lucide-svelte';

	export let open = false;

	let errorMessage = '';
	let disableSubmit = true;
	let modelSize = DEFAULT_MODEL;
	let language = 'auto';
	let sourceUrl = '';
	let fileInput;
	let selectedFile = null;
	let dragging = false;
	let submitting = false;
	let device = DEVICE;

	const modelHintKey = (m) => m.replace(/[.-](\w)/g, (_, c) => c.toUpperCase());
	let languageBeforeLock = null;

	// English-only models lock the language; the earlier choice returns afterwards.
	function syncLanguage(model) {
		if (isEnglishOnly(model)) {
			languageBeforeLock ??= language;
			language = 'en';
			return;
		}
		language = languageBeforeLock ?? language;
		languageBeforeLock = null;
		if (!languagesFor(model).includes(language)) language = 'auto';
	}

	$: languages = languagesFor(modelSize);
	$: englishOnly = isEnglishOnly(modelSize);
	$: syncLanguage(modelSize);

	// New parameters
	let beamSize = 5;
	let initialPrompt = '';
	let hotwords = '';

	// VAD settings. On by default: large-v3 invents text in quiet stretches and
	// after a recording ends, which VAD removes. The threshold is lowered from
	// faster-whisper's 0.5, which treated quiet meeting participants as silence
	// and dropped whole sentences; 0.2 kept all of their speech.
	let enableVad = true;
	let vadThreshold = '0.2';
	let vadMinSpeech = '';
	let vadMinSilence = '';

	// Diarization settings. On by default: most recordings are meetings, where
	// knowing who said what is the point (needs HF_TOKEN on the transcription API).
	let enableDiarize = true;
	let minSpeakers = '';
	let maxSpeakers = '';

	// Language and model as in the settings
	let wasOpen = false;
	$: if (open !== wasOpen) {
		wasOpen = open;
		if (open) applyDefaults();
	}

	async function applyDefaults() {
		const defaults = await loadDefaults();
		languageBeforeLock = null;
		modelSize = defaults.modelSize;
		language = defaults.language;
	}

	function handleDrop(e) {
		e.preventDefault();
		dragging = false;
		const f = e.dataTransfer.files[0];
		if (f) useFile(f);
	}

	function useFile(file) {
		selectedFile = file;
		sourceUrl = '';
	}

	function handleFileSelect(e) {
		const f = e.target.files?.[0];
		if (f) useFile(f);
	}

	function clearFile() {
		selectedFile = null;
		if (fileInput) fileInput.value = '';
	}

	async function sendForm() {
		if (sourceUrl && !validateURL(sourceUrl)) {
			toast.error($_('modals.transcription.toasts.invalidUrl'));
			return;
		}

		if (!sourceUrl && !selectedFile) {
			toast.error($_('modals.transcription.toasts.noFileOrUrl'));
			return;
		}

		let formData = new FormData();
		formData.append('language', language);
		formData.append('modelSize', modelSize);
		if (device == 'cuda' || device == 'cpu') {
			formData.append('device', device);
		} else {
			formData.append('device', 'cpu');
		}
		formData.append('sourceUrl', sourceUrl);
		if (sourceUrl == '') {
			formData.append('file', selectedFile);
		}
		if (!isParakeet(modelSize)) formData.append('beam_size', beamSize);
		if (!isParakeet(modelSize) && initialPrompt && initialPrompt.trim() !== '') {
			formData.append('initial_prompt', initialPrompt);
		}
		if (!isParakeet(modelSize) && hotwords && hotwords.trim() !== '') {
			formData.append('hotwords', hotwords);
		}
		if (enableVad) {
			formData.append('vad_filter', 'true');
			if (vadThreshold !== '') formData.append('vad_threshold', vadThreshold);
			if (vadMinSpeech !== '') formData.append('vad_min_speech_duration_ms', vadMinSpeech);
			if (vadMinSilence !== '') formData.append('vad_min_silence_duration_ms', vadMinSilence);
		}
		if (enableDiarize) {
			formData.append('diarize', 'true');
			if (minSpeakers !== '') formData.append('min_speakers', minSpeakers);
			if (maxSpeakers !== '') formData.append('max_speakers', maxSpeakers);
		}

		return new Promise((resolve, reject) => {
			const xhr = new XMLHttpRequest();

			xhr.upload.addEventListener('progress', (event) => {
				if (event.lengthComputable) {
					const percentCompleted = Math.round((event.loaded * 100) / event.total);
					uploadProgress.set(percentCompleted);
				}
			});

			xhr.addEventListener('load', () => {
				if (xhr.status === 200) {
					resolve(xhr.response);
					toast.success($_('modals.transcription.toasts.success'));
				} else {
					reject(xhr.statusText);
					toast.error($_('modals.transcription.toasts.uploadFailed'));
				}
				uploadProgress.set(0);
			});

			xhr.addEventListener('error', () => {
				reject(xhr.statusText);
				toast.error($_('modals.transcription.toasts.uploadError'));
				uploadProgress.set(0);
			});

			xhr.open('POST', `${CLIENT_API_HOST}/api/transcriptions`);
			xhr.send(formData);
		});
	}

	async function handleStart() {
		if (submitting) return;
		submitting = true;
		try {
			await sendForm();
			clearFile();
			sourceUrl = '';
			open = false;
		} catch (e) {
			console.error(e);
		} finally {
			submitting = false;
		}
	}

	$: if (sourceUrl && !validateURL(sourceUrl)) {
		errorMessage = $_('modals.transcription.errorValidUrl');
		disableSubmit = true;
	} else {
		errorMessage = '';
		disableSubmit = false;
	}
</script>

<Modal bind:open size="lg" label={$_('home.newTranscription')} let:close>
	<form class="space-y-5 p-7" on:submit|preventDefault={handleStart}>
		<div class="flex items-start justify-between gap-4">
			<h2 class="text-2xl font-bold tracking-tight">{$_('home.newTranscription')}</h2>
			<IconButton title={$_('common.close')} on:click={close}><X size={18} /></IconButton>
		</div>

		<!-- svelte-ignore a11y-no-static-element-interactions -->
		<div
			on:dragover|preventDefault={() => (dragging = true)}
			on:dragleave={() => (dragging = false)}
			on:drop={handleDrop}
			class="flex flex-col items-center gap-2 rounded-xl border-2 border-dashed px-6 py-8 text-center transition-colors {dragging
				? 'border-primary bg-secondary'
				: 'border-edge'}"
		>
			<input
				bind:this={fileInput}
				type="file"
				class="hidden"
				accept="audio/*,video/*"
				aria-label={$_('modals.transcription.pickFile')}
				on:change={handleFileSelect}
			/>
			{#if selectedFile}
				<p class="break-all font-semibold">{selectedFile.name}</p>
				<p class="text-muted-foreground">{(selectedFile.size / 1024 / 1024).toFixed(1)} MB</p>
				<Button variant="secondary" on:click={clearFile}>{$_('modals.transcription.otherFile')}</Button>
			{:else}
				<Button variant="secondary" on:click={() => fileInput.click()}>
					{$_('modals.transcription.pickFile')}
				</Button>
				<p class="text-muted-foreground">{$_('modals.transcription.dropHint')}</p>
			{/if}
		</div>

		{#if !selectedFile}
			<div class="space-y-1.5">
				<label for="sourceUrl" class="text-sm font-semibold">{$_('modals.transcription.sourceUrl')}</label>
				<Input
					id="sourceUrl"
					bind:value={sourceUrl}
					placeholder={$_('modals.transcription.sourceUrlPlaceholder')}
				/>
				{#if errorMessage}<p class="text-warn" role="alert">{errorMessage}</p>{/if}
			</div>
		{/if}

		<div class="grid gap-4 sm:grid-cols-2">
			<div class="space-y-1.5">
				<label for="file-language" class="text-sm font-semibold">{$_('modals.transcription.language')}</label>
				<Select id="file-language" bind:value={language} disabled={englishOnly}>
					{#each languages as l (l)}
						<option value={l}>
							{l === 'auto' ? $_('settings.autoLanguage') : getLanguageLabel(l, $locale)}
						</option>
					{/each}
				</Select>
			</div>
			<div class="space-y-1.5">
				<label for="modelSize" class="text-sm font-semibold">{$_('modals.transcription.whisperModel')}</label>
				<Select id="modelSize" bind:value={modelSize}>
					{#each MODEL_GROUPS as group}
						<optgroup label={group.name}>
							{#each group.models as m}
								<option value={m}>
									{isParakeet(m)
										? modelLabel(m)
										: `${m}, ${$_(`modals.transcription.modelHints.${modelHintKey(m)}`)}`}
								</option>
							{/each}
						</optgroup>
					{/each}
				</Select>
			</div>
		</div>

		<div>
			<Switch bind:checked={enableDiarize} label={$_('modals.transcription.diarize')} />
			{#if enableDiarize}
				<div class="mt-1 grid gap-4 sm:grid-cols-2">
					<div class="space-y-1.5">
						<label for="minSpeakers" class="text-sm font-semibold">{$_('modals.transcription.minSpeakers')}</label>
						<Input
							id="minSpeakers"
							type="number"
							min="1"
							bind:value={minSpeakers}
							placeholder={$_('modals.transcription.anyNumber')}
						/>
					</div>
					<div class="space-y-1.5">
						<label for="maxSpeakers" class="text-sm font-semibold">{$_('modals.transcription.maxSpeakers')}</label>
						<Input
							id="maxSpeakers"
							type="number"
							min="1"
							bind:value={maxSpeakers}
							placeholder={$_('modals.transcription.anyNumber')}
						/>
					</div>
				</div>
			{/if}
		</div>

		<details>
			<summary class="cursor-pointer py-2.5 font-semibold">{$_('meetings.more')}</summary>
			<div class="space-y-4 pt-2">
				{#if env.PUBLIC_WHISHPER_PROFILE == 'gpu'}
					<div class="space-y-1.5">
						<label for="device" class="text-sm font-semibold">{$_('modals.transcription.device')}</label>
						<Select id="device" bind:value={device}>
							<option value="cuda">{$_('modals.transcription.deviceGpu')}</option>
							<option value="cpu">{$_('modals.transcription.deviceCpu')}</option>
						</Select>
					</div>
				{/if}
				{#if isParakeet(modelSize)}
					<p class="text-muted-foreground">{$_('modals.transcription.parakeetHint')}</p>
				{:else}
					<div class="space-y-1.5">
						<label for="initialPrompt" class="text-sm font-semibold">
							{$_('modals.transcription.initialPrompt')}
						</label>
						<Textarea
							id="initialPrompt"
							rows="2"
							bind:value={initialPrompt}
							placeholder={$_('modals.transcription.initialPromptPlaceholder')}
						/>
					</div>
					<div class="grid gap-4 sm:grid-cols-[2fr_1fr]">
						<div class="space-y-1.5">
							<label for="hotwords" class="text-sm font-semibold">{$_('modals.transcription.hotwords')}</label>
							<Input
								id="hotwords"
								bind:value={hotwords}
								placeholder={$_('modals.transcription.hotwordsPlaceholder')}
							/>
						</div>
						<div class="space-y-1.5">
							<label for="beamSize" class="text-sm font-semibold">{$_('modals.transcription.beamSize')}</label>
							<Input id="beamSize" type="number" min="1" max="20" bind:value={beamSize} />
						</div>
					</div>
				{/if}
				<Switch bind:checked={enableVad} label={$_('modals.transcription.enableVad')} />
				{#if enableVad}
					<div class="grid items-end gap-4 sm:grid-cols-3">
						<div class="space-y-1.5">
							<label for="vadThreshold" class="text-sm font-semibold">{$_('modals.transcription.vadThreshold')}</label>
							<Input
								id="vadThreshold"
								type="number"
								min="0"
								max="1"
								step="0.01"
								bind:value={vadThreshold}
								placeholder={$_('modals.transcription.vadThresholdPlaceholder')}
							/>
						</div>
						<div class="space-y-1.5">
							<label for="vadMinSpeech" class="text-sm font-semibold">{$_('modals.transcription.vadMinSpeech')}</label>
							<Input
								id="vadMinSpeech"
								type="number"
								min="0"
								bind:value={vadMinSpeech}
								placeholder={$_('modals.transcription.vadMinSpeechPlaceholder')}
							/>
						</div>
						<div class="space-y-1.5">
							<label for="vadMinSilence" class="text-sm font-semibold">
								{$_('modals.transcription.vadMinSilence')}
							</label>
							<Input
								id="vadMinSilence"
								type="number"
								min="0"
								bind:value={vadMinSilence}
								placeholder={$_('modals.transcription.vadMinSilencePlaceholder')}
							/>
						</div>
					</div>
				{/if}
			</div>
		</details>

		<div class="flex flex-wrap items-center justify-end gap-2.5">
			{#if $uploadProgress > 0}
				<p class="mr-auto tabular-nums" role="status">{$_('common.uploading')} {$uploadProgress} %</p>
			{/if}
			<Button variant="secondary" on:click={close}>{$_('common.cancel')}</Button>
			<Button type="submit" disabled={disableSubmit || submitting || (!selectedFile && !sourceUrl)}>
				{$_('modals.transcription.start')}
			</Button>
		</div>
	</form>
</Modal>
