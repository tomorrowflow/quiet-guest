<script>
	import { onDestroy, onMount } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _, locale } from 'svelte-i18n';
	import { ask } from '$lib/confirm';
	import { DEVICE, calendarRequest, withDefaults } from '$lib/defaults';
	import { formatTime } from '$lib/dates';
	import { chooseLocale, supportedLocales } from '$lib/i18n';
	import { languages as translationLanguages, serviceAvailable } from '$lib/live';
	import { MEETING_LANGUAGES, MODEL_GROUPS, languagesFor, modelLabel } from '$lib/models';
	import { preparePicture } from '$lib/picture';
	import { transcriptions } from '$lib/stores';
	import { THEMES, theme } from '$lib/theme';
	import { CLIENT_API_HOST } from '$lib/utils';
	import { voiceRequest } from '$lib/voices';
	import SettingsSection from '$lib/components/SettingsSection.svelte';
	import Banner from '$lib/components/ui/Banner.svelte';
	import Button from '$lib/components/ui/Button.svelte';
	import Chips from '$lib/components/ui/Chips.svelte';
	import IconButton from '$lib/components/ui/IconButton.svelte';
	import Input from '$lib/components/ui/Input.svelte';
	import PageTitle from '$lib/components/ui/PageTitle.svelte';
	import Select from '$lib/components/ui/Select.svelte';

	import { Trash2 } from 'lucide-svelte';

	const version = __APP_VERSION__; // see vite.config.js
	const POLL_INTERVAL = 3000;

	let calendar = null; // see GET /api/calendar
	let meetings = null; // see GET /api/meetings/settings
	let system = null; // see GET /api/system
	let voices = null; // see GET /api/voices
	let recognize = false;
	let form = null; // the calendar settings being edited, filled once
	let announcement = '';
	let pictureInput;
	let pictureVersion = 0; // makes the browser load it again
	let failed = false;
	let busy = false;
	let timer;

	$: chosen = meetings?.announcements?.find((a) => a.language === announcement);
	$: languages = form ? MEETING_LANGUAGES.filter((l) => languagesFor(form.modelSize).includes(l)) : [];

	onMount(() => {
		load();
		timer = setInterval(refresh, POLL_INTERVAL);
	});
	onDestroy(() => clearInterval(timer));

	async function get(path, options = {}) {
		const res = await fetch(`${CLIENT_API_HOST}${path}`, options);
		if (!res.ok) throw new Error(await res.text());
		return res.json();
	}

	async function load() {
		try {
			[meetings, system, voices] = await Promise.all([
				get('/api/meetings/settings'),
				get('/api/system'),
				voiceRequest()
			]);
			recognize = voices.enabled;
			announcement = meetings.settings.announcement;
			await refresh();
			failed = !calendar;
		} catch (err) {
			console.warn('Could not load the settings:', err);
			failed = true;
		}
	}

	async function refresh() {
		try {
			calendar = await (await calendarRequest()).json();
			form ??= withDefaults(calendar.settings);
		} catch (err) {
			console.warn('Could not load the calendar:', err);
		}
	}

	async function run(action) {
		if (busy) return;
		busy = true;
		try {
			await action();
		} catch (err) {
			toast.error(`${$_('calendar.failed')}: ${err.message}`);
		} finally {
			busy = false;
		}
	}

	const connect = () =>
		run(async () => {
			await calendarRequest('/login', { method: 'POST' });
			await refresh();
		});

	async function disconnect() {
		const sure = await ask({
			title: $_('calendar.disconnectTitle'),
			text: $_('calendar.confirmDisconnect'),
			yes: $_('calendar.disconnect'),
			danger: true
		});
		if (sure !== 'yes') return;
		run(async () => {
			await calendarRequest('/login', { method: 'DELETE' });
			await refresh();
		});
	}

	// Every change is saved at once, one after the other.
	let queue = Promise.resolve();
	function save() {
		// Not every model knows every language.
		const known = languagesFor(form.modelSize);
		if (!known.includes(form.language)) form.language = known[0];
		const settings = { ...form, device: DEVICE };
		queue = queue.then(async () => {
			try {
				await calendarRequest('/settings', {
					method: 'PUT',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify(settings)
				});
				toast.success($_('calendar.saved'), { id: 'settings' });
			} catch (err) {
				toast.error(`${$_('calendar.failed')}: ${err.message}`);
			}
		});
	}

	const saveAnnouncement = () =>
		run(async () => {
			try {
				meetings.settings = await get('/api/meetings/settings', {
					method: 'PUT',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({ announcement })
				});
				toast.success($_('calendar.saved'), { id: 'settings' });
			} catch (err) {
				announcement = meetings.settings.announcement;
				throw err;
			}
		});

	const changePicture = (options) =>
		run(async () => {
			const res = await fetch(`${CLIENT_API_HOST}/api/meeting-picture`, options);
			if (!res.ok) throw new Error(await res.text());
			meetings.ownPicture = options.method === 'PUT';
			pictureVersion++;
			toast.success($_('calendar.saved'), { id: 'settings' });
		});

	async function choosePicture() {
		const file = pictureInput.files[0];
		pictureInput.value = ''; // so that the same file can be chosen again
		if (!file) return;
		let body;
		try {
			body = await preparePicture(file);
		} catch (err) {
			toast.error($_('settings.pictureFailed'));
			return;
		}
		changePicture({ method: 'PUT', headers: { 'Content-Type': body.type }, body });
	}

	const saveVoices = () =>
		run(async () => {
			try {
				if (!recognize) {
					const answer = await ask({
						title: $_('voices.offTitle'),
						text: $_('voices.offText'),
						yes: $_('voices.offDelete'),
						no: $_('voices.offKeep'),
						danger: true
					});
					if (!answer) {
						recognize = true;
						return;
					}
					// Off first, so that nothing new is learned in between.
					voices = await switchVoices(false);
					if (answer === 'yes') voices = await voiceRequest('', { method: 'DELETE' });
				} else {
					voices = await switchVoices(true);
				}
				toast.success($_('calendar.saved'), { id: 'settings' });
			} catch (err) {
				recognize = voices.enabled;
				throw err;
			}
		});

	const switchVoices = (enabled) =>
		voiceRequest('/settings', {
			method: 'PUT',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ enabled })
		});

	async function deleteVoice(voice) {
		const sure = await ask({
			title: $_('voices.deleteTitle', { values: { name: voice.name } }),
			text: $_('voices.deleteText'),
			yes: $_('common.delete'),
			danger: true
		});
		if (sure !== 'yes') return;
		run(async () => (voices = await voiceRequest(`/${voice.id}`, { method: 'DELETE' })));
	}

	const languageName = (code, locale) =>
		code === 'auto' ? $_('settings.autoLanguage') : new Intl.DisplayNames([locale ?? 'en'], { type: 'language' }).of(code);

	const size = (bytes) =>
		bytes < 1e9 ? `${Math.round(bytes / 1e6)} MB` : `${(bytes / 1e9).toFixed(1)} GB`;

	$: facts = system
		? [
				['recordings', $_('settings.count', { values: { count: $transcriptions.length, size: size(system.bytes) } })],
				['transcription', $_($serviceAvailable ? 'settings.running' : 'settings.notRunning')],
				['meetings', $_(system.meetings ? 'settings.setUp' : 'settings.notSetUp')],
				['summaries', $_(system.summaries ? 'settings.setUp' : 'settings.notSetUp')],
				['translations', $_($translationLanguages.length ? 'settings.running' : 'settings.notRunning')]
		  ]
		: [];
</script>

<div class="max-w-4xl">
	<div class="mb-8"><PageTitle title={$_('settings.title')} /></div>
	{#if failed}
		<div class="mb-8">
			<Banner retryLabel={$_('common.refresh')} on:click={load}>{$_('settings.loadFailed')}</Banner>
		</div>
	{/if}

	{#if form && calendar && meetings}
		<SettingsSection title="Outlook" text={$_('calendar.intro')}>
			{#if !calendar.available}
				<p class="text-muted-foreground">
					{$_(meetings.enabled ? 'calendar.notConfigured' : 'settings.noAttendee')}
				</p>
			{:else}
				<div class="space-y-3" role="status">
					{#if calendar.login}
						<p>{$_('calendar.enterCode')}</p>
						<p class="select-all text-2xl font-bold tracking-widest">{calendar.login.code}</p>
						<a href={calendar.login.url} target="_blank" rel="noreferrer" class="break-all font-semibold underline">
							{calendar.login.url}
						</a>
					{:else if calendar.connected}
						<p>
							<strong>{$_('calendar.connected')}</strong>
							{#if calendar.checkedAt}
								{$_('calendar.checked', { values: { time: formatTime(new Date(calendar.checkedAt), $locale) } })}
							{/if}
						</p>
					{/if}
					{#if calendar.error}<p class="whitespace-pre-line text-warn">{calendar.error}</p>{/if}
					<div class="flex flex-wrap gap-2.5">
						{#if !calendar.login && (!calendar.connected || calendar.error)}
							<Button variant={calendar.connected ? 'secondary' : 'primary'} disabled={busy} on:click={connect}>
								{$_(calendar.connected ? 'calendar.reconnect' : 'calendar.connect')}
							</Button>
						{/if}
						{#if calendar.connected}
							<Button variant="secondary" disabled={busy} on:click={disconnect}>
								{$_('calendar.disconnect')}
							</Button>
						{/if}
					</div>
				</div>
				{#if calendar.connected}
					<div class="space-y-1.5">
						<p class="text-sm font-semibold">{$_('calendar.title')}</p>
						<Chips
							label={$_('calendar.title')}
							bind:value={form.paused}
							on:change={save}
							options={[
								{ value: false, label: $_('calendar.on') },
								{ value: true, label: $_('calendar.paused') }
							]}
						/>
						{#if form.paused}<p class="text-sm text-muted-foreground">{$_('calendar.pausedHint')}</p>{/if}
					</div>
					<div class="space-y-1.5">
						<label class="text-sm font-semibold" for="category">{$_('calendar.category')}</label>
						<Input
							id="category"
							maxlength="255"
							list="calendar-categories"
							autocomplete="off"
							bind:value={form.category}
							on:change={save}
						/>
						<datalist id="calendar-categories">
							{#each calendar.categories as category}<option value={category} />{/each}
						</datalist>
						<p class="text-sm text-muted-foreground">{$_('calendar.categoryHint')}</p>
					</div>
				{/if}
			{/if}
		</SettingsSection>

		{#if meetings.enabled}
			<SettingsSection title={$_('settings.inMeeting')} text={$_('settings.inMeetingIntro')}>
				<div class="space-y-1.5">
					<label class="text-sm font-semibold" for="bot-name">{$_('meetings.botName')}</label>
					<Input id="bot-name" maxlength="60" bind:value={form.botName} on:change={save} />
				</div>
				<div class="space-y-2.5">
					<p class="text-sm font-semibold">{$_('settings.picture')}</p>
					<img
						src="{CLIENT_API_HOST}/api/meeting-picture?v={pictureVersion}"
						alt={$_(meetings.ownPicture ? 'settings.pictureOwn' : 'settings.pictureStandard')}
						width="1280"
						height="640"
						class="w-full max-w-sm rounded-lg border border-border"
					/>
					<input
						bind:this={pictureInput}
						type="file"
						accept="image/*"
						class="hidden"
						aria-label={$_('settings.pictureChoose')}
						on:change={choosePicture}
					/>
					<div class="flex flex-wrap gap-2.5">
						<Button variant="secondary" disabled={busy} on:click={() => pictureInput.click()}>
							{$_('settings.pictureChoose')}
						</Button>
						{#if meetings.ownPicture}
							<Button variant="ghost" disabled={busy} on:click={() => changePicture({ method: 'DELETE' })}>
								{$_('settings.pictureReset')}
							</Button>
						{/if}
					</div>
					<p class="text-sm text-muted-foreground">
						{$_(meetings.ownPicture ? 'settings.pictureOwnHint' : 'settings.pictureHint')}
					</p>
				</div>
				<div class="space-y-1.5">
					<p class="text-sm font-semibold">{$_('settings.announcement')}</p>
					<Chips
						label={$_('settings.announcement')}
						bind:value={announcement}
						disabled={busy}
						on:change={saveAnnouncement}
						options={[
							...meetings.announcements.map((a) => ({
								value: a.language,
								label: $_(`settings.languages.${a.language}`)
							})),
							{ value: '', label: $_('settings.announcementOff') }
						]}
					/>
				</div>
				{#if chosen}
					<blockquote lang={chosen.language} class="rounded-lg border border-border px-4 py-3">{chosen.text}</blockquote>
					{#key chosen.language}
						<!-- svelte-ignore a11y-media-has-caption -->
						<audio
							controls
							preload="none"
							class="w-full"
							aria-label={$_('settings.listen')}
							src="{CLIENT_API_HOST}/api/announcements/{chosen.language}"
						/>
					{/key}
				{/if}
				<p class="text-sm text-muted-foreground">{$_('settings.announcementHint')}</p>
			</SettingsSection>
		{/if}

		<SettingsSection title={$_('settings.transcripts')} text={$_('settings.transcriptsIntro')}>
			<div class="space-y-1.5">
				<label class="text-sm font-semibold" for="language">{$_('meetings.language')}</label>
				<Select id="language" bind:value={form.language} on:change={save}>
					{#each languages as l (l)}<option value={l}>{languageName(l, $locale)}</option>{/each}
				</Select>
			</div>
			<div class="space-y-1.5">
				<label class="text-sm font-semibold" for="model">{$_('modals.transcription.whisperModel')}</label>
				<Select id="model" bind:value={form.modelSize} on:change={save}>
					{#each MODEL_GROUPS as group}
						<optgroup label={group.name}>
							{#each group.models as m}<option value={m}>{modelLabel(m)}</option>{/each}
						</optgroup>
					{/each}
				</Select>
				<p class="text-sm text-muted-foreground">{$_('settings.modelHint')}</p>
			</div>
			<div>
				<Button variant="secondary" href="/dictionary">{$_('settings.openDictionary')}</Button>
			</div>
		</SettingsSection>
	{/if}

	{#if voices}
		<SettingsSection title={$_('voices.title')} text={$_('voices.intro')}>
			<div class="space-y-1.5">
				<p class="text-sm font-semibold">{$_('voices.recognize')}</p>
				<Chips
					label={$_('voices.recognize')}
					bind:value={recognize}
					disabled={busy}
					on:change={saveVoices}
					options={[
						{ value: true, label: $_('calendar.on') },
						{ value: false, label: $_('settings.announcementOff') }
					]}
				/>
				<p class="text-sm text-muted-foreground">{$_('voices.consent')}</p>
			</div>
			{#if voices.voices.length}
				<ul class="border-b border-border">
					{#each voices.voices as voice (voice.id)}
						<li class="flex items-center gap-4 border-t border-border py-1.5">
							<span class="min-w-0 flex-1 break-words font-semibold">{voice.name}</span>
							<span class="shrink-0 text-sm text-muted-foreground">
								{$_('voices.recordings', { values: { count: voice.recordings } })}
							</span>
							<IconButton
								title={$_('voices.deleteLabel', { values: { name: voice.name } })}
								disabled={busy}
								on:click={() => deleteVoice(voice)}><Trash2 size={18} /></IconButton
							>
						</li>
					{/each}
				</ul>
			{/if}
			{#if voices.enabled}
				<p class="text-sm text-muted-foreground">{$_('voices.how')}</p>
			{/if}
		</SettingsSection>
	{/if}

	<SettingsSection title={$_('settings.app')} text={$_('settings.appIntro')}>
		<div class="space-y-1.5">
			<label class="text-sm font-semibold" for="theme">{$_('settings.appearance')}</label>
			<Select id="theme" bind:value={$theme}>
				{#each THEMES as t}<option value={t}>{$_(`settings.themes.${t}`)}</option>{/each}
			</Select>
		</div>
		<div class="space-y-1.5">
			<label class="text-sm font-semibold" for="locale">{$_('settings.appLanguage')}</label>
			<Select id="locale" value={$locale} on:change={(e) => chooseLocale(e.currentTarget.value)}>
				{#each supportedLocales as l (l)}
					<option value={l}>{new Intl.DisplayNames([l], { type: 'language' }).of(l)}</option>
				{/each}
			</Select>
		</div>
		<dl class="border-b border-border">
			{#each facts as [key, value] (key)}
				<div class="flex gap-4 border-t border-border py-2.5">
					<dt class="w-36 shrink-0 text-muted-foreground">{$_(`settings.facts.${key}`)}</dt>
					<dd>{value}</dd>
				</div>
			{/each}
			<div class="flex gap-4 border-t border-border py-2.5">
				<dt class="w-36 shrink-0 text-muted-foreground">{$_('settings.facts.about')}</dt>
				<dd>
					Quiet Guest {version}, {$_('settings.basedOn')}
					<a class="underline" href="https://github.com/DevDema/whishper">Whishper Reloaded</a> &
					<a class="underline" href="https://github.com/pluja/whishper">Whishper</a>. {$_('settings.licence')}
				</dd>
			</div>
		</dl>
	</SettingsSection>
</div>
