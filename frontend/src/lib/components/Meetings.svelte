<script>
	import { onDestroy, onMount } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { env } from '$env/dynamic/public';
	import { DEFAULT_MODEL, MODEL_GROUPS, languagesFor, modelLabel } from '$lib/models';
	import { CLIENT_API_HOST } from '$lib/utils';
	import CalendarDialog from './CalendarDialog.svelte';
	import Button from './ui/Button.svelte';
	import Input from './ui/Input.svelte';
	import Modal from './ui/Modal.svelte';
	import Select from './ui/Select.svelte';
	import { CalendarCheck, TriangleAlert, Video, VideoOff, X } from 'lucide-svelte';

	export let open = false; // the dialog for sending a bot
	export let enabled = false; // whether the backend can record meetings

	const POLL_INTERVAL = 5000;
	const LANGUAGES = ['auto', 'de', 'en', 'es', 'fr', 'it', 'nl', 'pl', 'pt'];

	let meetings = [];
	let unlinked = []; // marked in the calendar, but without a link to join
	let skipped = []; // in the calendar, but cancelled here
	let calendarAvailable = false;
	let calendarOpen = false;
	let link = '';
	let title = '';
	let joinAt = '';
	let botName = 'Whishper (recording)';
	let language = 'auto';
	let modelSize = DEFAULT_MODEL;
	$: languages = LANGUAGES.filter((l) => languagesFor(modelSize).includes(l));
	$: if (!languages.includes(language)) language = languages[0];
	let sending = false;
	let busy = {}; // meetings being stopped, by id
	let timer;

	onMount(refresh);
	onMount(async () => {
		try {
			const res = await fetch(`${CLIENT_API_HOST}/api/calendar`);
			calendarAvailable = res.ok && (await res.json()).available;
		} catch (err) {
			console.warn('Could not load the calendar:', err);
		}
	});
	onDestroy(() => clearInterval(timer));

	async function request(path = '', options = {}) {
		const res = await fetch(`${CLIENT_API_HOST}/api/meetings${path}`, options);
		if (!res.ok) throw new Error(await res.text());
		return res;
	}

	// A meeting disappears from this list when its transcription appears in the one
	// below, which the page learns about by itself.
	async function refresh() {
		try {
			const state = await (await request()).json();
			enabled = state.enabled;
			meetings = state.meetings;
			unlinked = state.unlinked ?? [];
			skipped = state.skipped ?? [];
		} catch (err) {
			console.warn('Could not load the meetings:', err);
		}
		clearInterval(timer);
		if (enabled) timer = setInterval(refresh, POLL_INTERVAL);
	}

	async function send() {
		if (sending) return;
		sending = true;
		try {
			await request('', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({
					url: link.trim(),
					title: title.trim() || $_('meetings.untitled'),
					botName,
					joinAt: joinAt ? new Date(joinAt).toISOString() : null,
					language,
					modelSize,
					device: env.PUBLIC_WHISHPER_PROFILE == 'gpu' ? 'cuda' : 'cpu'
				})
			});
			link = title = joinAt = '';
			open = false;
			refresh();
		} catch (err) {
			toast.error(`${$_('meetings.sendFailed')}: ${err.message}`);
		} finally {
			sending = false;
		}
	}

	async function unskip(meeting) {
		busy = { ...busy, [meeting.id]: true };
		try {
			const res = await fetch(`${CLIENT_API_HOST}/api/calendar/unskip`, {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ id: meeting.id })
			});
			if (!res.ok) throw new Error(await res.text());
			toast.success($_('calendar.unskipped'));
			await refresh();
		} catch (err) {
			toast.error(`${$_('calendar.failed')}: ${err.message}`);
		} finally {
			busy = { ...busy, [meeting.id]: false };
		}
	}

	const isLive = (meeting) => !['scheduled', 'failed'].includes(meeting.phase);

	async function stop(meeting) {
		if (isLive(meeting) && !confirm($_('meetings.confirmStop'))) return;
		busy = { ...busy, [meeting.id]: true };
		try {
			await request(`/${meeting.id}`, { method: 'DELETE' });
			await refresh();
		} catch (err) {
			toast.error(`${$_('meetings.stopFailed')}: ${err.message}`);
		} finally {
			busy = { ...busy, [meeting.id]: false };
		}
	}
</script>

{#if unlinked.length}
	<ul class="space-y-2">
		{#each unlinked as meeting (meeting.id)}
			<li class="flex items-center gap-3 rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-[0.85rem]">
				<TriangleAlert size={16} class="shrink-0 text-amber-500" />
				<div class="min-w-0 flex-1">
					<p class="truncate font-medium text-foreground">{meeting.title}</p>
					<p class="text-[0.75rem] text-muted-foreground">
						{new Date(meeting.start).toLocaleString()} · {$_('calendar.noLink')}
					</p>
				</div>
			</li>
		{/each}
	</ul>
{/if}

{#if meetings.length}
	<ul class="space-y-2">
		{#each meetings as meeting (meeting.id)}
			<li class="flex items-center gap-3 rounded-xl border border-border bg-card px-4 py-3 text-[0.85rem]">
				<Video size={16} class={meeting.phase === 'recording' ? 'text-red-400' : 'text-muted-foreground'} />
				<div class="min-w-0 flex-1">
					<p class="truncate font-medium text-foreground">{meeting.title}</p>
					<p class="text-[0.75rem] text-muted-foreground" role="status">
						{#if meeting.phase === 'scheduled' && meeting.joinAt}
							{$_('meetings.scheduledFor', {
								values: { time: new Date(meeting.joinAt).toLocaleString() }
							})}
						{:else}
							{$_(`meetings.phase.${meeting.phase}`)}
						{/if}
						{#if meeting.phase === 'scheduled' && meeting.calendar}
							· {$_(meeting.calendar === 'kept' ? 'calendar.kept' : 'calendar.fromCalendar')}
						{/if}
						{#if meeting.error}<span class="text-red-400">{meeting.error}</span>{/if}
					</p>
				</div>
				{#if meeting.phase !== 'finishing'}
					<Button size="sm" variant="secondary" disabled={busy[meeting.id]} on:click={() => stop(meeting)}>
						{#if isLive(meeting)}
							{$_('meetings.stop')}
						{:else if meeting.phase === 'scheduled'}
							{$_(meeting.calendar ? 'calendar.skip' : 'meetings.cancel')}
						{:else}
							{$_('meetings.dismiss')}
						{/if}
					</Button>
				{/if}
			</li>
		{/each}
	</ul>
{/if}

{#if skipped.length}
	<ul class="space-y-2">
		{#each skipped as meeting (meeting.id)}
			<li class="flex items-center gap-3 rounded-xl border border-dashed border-border px-4 py-3 text-[0.85rem]">
				<VideoOff size={16} class="shrink-0 text-muted-foreground" />
				<div class="min-w-0 flex-1">
					<p class="truncate font-medium text-muted-foreground">{meeting.title}</p>
					<p class="text-[0.75rem] text-muted-foreground">
						{new Date(meeting.start).toLocaleString()} · {$_('calendar.skipped')}
					</p>
				</div>
				<Button size="sm" variant="secondary" disabled={busy[meeting.id]} on:click={() => unskip(meeting)}>
					{$_('calendar.unskip')}
				</Button>
			</li>
		{/each}
	</ul>
{/if}

<Modal bind:open size="md" let:close>
	<div class="flex items-center justify-between border-b border-border px-6 pb-4 pt-5">
		<h3 class="text-[0.95rem] font-semibold text-foreground">{$_('meetings.record')}</h3>
		<button
			type="button"
			on:click={close}
			aria-label={$_('common.close')}
			class="flex h-7 w-7 items-center justify-center rounded-lg text-muted-foreground hover:bg-muted hover:text-foreground"
		>
			<X size={15} />
		</button>
	</div>
	<form class="space-y-4 px-6 py-5 text-[0.75rem] text-muted-foreground" on:submit|preventDefault={send}>
		<div class="space-y-1.5">
			<label for="meeting-link">{$_('meetings.link')}</label>
			<Input id="meeting-link" type="url" required bind:value={link} placeholder={$_('meetings.linkPlaceholder')} />
		</div>
		<div class="space-y-1.5">
			<label for="meeting-title">{$_('meetings.title')}</label>
			<Input id="meeting-title" maxlength="120" bind:value={title} placeholder={$_('meetings.titlePlaceholder')} />
		</div>
		<div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
			<div class="space-y-1.5">
				<label for="meeting-time">{$_('meetings.joinAt')}</label>
				<Input id="meeting-time" type="datetime-local" bind:value={joinAt} />
				<p class="text-[0.7rem]">{$_('meetings.joinNow')}</p>
			</div>
			<div class="space-y-1.5">
				<label for="meeting-language">{$_('meetings.language')}</label>
				<Select id="meeting-language" bind:value={language}>
					{#each languages as l}<option value={l}>{l}</option>{/each}
				</Select>
			</div>
		</div>
		<div class="space-y-1.5">
			<label for="meeting-model">{$_('modals.transcription.whisperModel')}</label>
			<Select id="meeting-model" bind:value={modelSize}>
				{#each MODEL_GROUPS as group}
					<optgroup label={group.name}>
						{#each group.models as m}<option value={m}>{modelLabel(m)}</option>{/each}
					</optgroup>
				{/each}
			</Select>
		</div>
		<div class="space-y-1.5">
			<label for="meeting-bot">{$_('meetings.botName')}</label>
			<Input id="meeting-bot" maxlength="60" bind:value={botName} />
		</div>
		<p class="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[0.78rem] text-foreground">
			{$_('meetings.notice')}
		</p>
		<Button type="submit" disabled={sending || !link.trim()}>
			<Video size={15} />
			{$_('meetings.send')}
		</Button>
	</form>
	{#if calendarAvailable}
		<div class="border-t border-border px-6 py-4">
			<Button
				size="sm"
				variant="ghost"
				on:click={() => {
					close();
					calendarOpen = true;
				}}
			>
				<CalendarCheck size={15} />
				{$_('calendar.title')}
			</Button>
		</div>
	{/if}
</Modal>

<CalendarDialog bind:open={calendarOpen} languages={LANGUAGES} />
