<script>
	import { onDestroy, onMount } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _, locale } from 'svelte-i18n';
	import { Link, Upload } from 'lucide-svelte';
	import { ask } from '$lib/confirm';
	import { formatDay, formatLongDay, formatTime, startOfDay } from '$lib/dates';
	import { calendarRequest } from '$lib/defaults';
	import { loadTranscriptions, serviceAvailable } from '$lib/live';
	import { idDate, recordingDate, recordingState, recordingTitle } from '$lib/recordings';
	import { dialog, transcriptions, uploadProgress } from '$lib/stores';
	import { CLIENT_API_HOST } from '$lib/utils';
	import ModalRecordMeeting from '$lib/components/ModalRecordMeeting.svelte';
	import Banner from '$lib/components/ui/Banner.svelte';
	import Button from '$lib/components/ui/Button.svelte';
	import PageTitle from '$lib/components/ui/PageTitle.svelte';

	const POLL_INTERVAL = 5000;

	let state = null; // of the meetings, see GET /api/meetings
	let calendar = null;
	let failed = false;
	let busy = {}; // meetings being changed, by id
	let recordOpen = false;
	let planned = null;
	let now = new Date();
	let timer;

	onMount(() => {
		loadTranscriptions(); // summaries and names may have changed
		// The menu bar app links to the dialogs.
		const wanted = new URLSearchParams(location.search).get('new');
		if (wanted) history.replaceState(history.state, '', '/');
		if (wanted === 'meeting') record();
		if (wanted === 'file') dialog.set({ name: 'transcribe' });
		refresh();
		timer = setInterval(refresh, POLL_INTERVAL);
	});
	onDestroy(() => clearInterval(timer));

	async function request(path = '', options = {}) {
		const res = await fetch(`${CLIENT_API_HOST}/api/meetings${path}`, options);
		if (!res.ok) throw new Error(await res.text());
		return res;
	}

	async function refresh() {
		now = new Date();
		try {
			const [meetings, settings] = await Promise.all([request(), calendarRequest()]);
			state = await meetings.json();
			calendar = await settings.json();
			failed = false;
		} catch (err) {
			console.warn('Could not load the meetings:', err);
			failed = true;
		}
	}

	$: days = groupByDay(
		[
			...$transcriptions
				.filter((tr) => tr.meeting && +startOfDay(recordingDate(tr)) === +startOfDay(now))
				.map((tr) => ({ kind: 'recording', id: tr.id, at: recordingDate(tr), title: recordingTitle(tr), tr })),
			...(state?.meetings ?? []).map((m) => ({
				kind: 'meeting',
				id: m.id,
				at: m.joinAt ? new Date(m.joinAt) : idDate(m.id),
				title: m.title,
				meeting: m
			})),
			...(state?.unlinked ?? [])
				.filter((m) => !(state.meetings ?? []).some((other) => isSame(m, other)))
				.map((m) => ({ kind: 'unlinked', id: m.id, at: new Date(m.start), title: m.title, start: m.start })),
			...(state?.skipped ?? []).map((m) => ({ kind: 'skipped', id: m.id, at: new Date(m.start), title: m.title }))
		],
		now
	);

	// A link was added here, but not in the calendar.
	const isSame = (event, meeting) =>
		meeting.title === event.title &&
		(!meeting.joinAt || Math.abs(new Date(meeting.joinAt) - new Date(event.start)) < 60000);

	// Whatever is still listed from an earlier day has to be seen, so it counts as today.
	function groupByDay(rows, now) {
		const today = startOfDay(now);
		const groups = new Map([[+today, []]]);
		for (const row of rows.sort((a, b) => a.at - b.at)) {
			const day = Math.max(+startOfDay(row.at), +today);
			groups.set(day, [...(groups.get(day) ?? []), row]);
		}
		return [...groups].sort(([a], [b]) => a - b).map(([day, rows]) => ({ day: new Date(day), rows }));
	}

	async function change(id, action, failure) {
		busy = { ...busy, [id]: true };
		try {
			await action();
			await refresh();
		} catch (err) {
			toast.error(`${$_(failure)}: ${err.message}`);
		} finally {
			busy = { ...busy, [id]: false };
		}
	}

	async function stop(meeting) {
		if (meeting.phase === 'recording') {
			const sure = await ask({
				title: $_('meetings.stopTitle'),
				text: $_('meetings.confirmStop'),
				yes: $_('meetings.stop'),
				danger: true
			});
			if (sure !== 'yes') return;
		}
		change(meeting.id, () => request(`/${meeting.id}`, { method: 'DELETE' }), 'meetings.stopFailed');
	}

	const unskip = (id) =>
		change(
			id,
			async () => {
				await calendarRequest('/unskip', {
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify({ id })
				});
				toast.success($_('calendar.unskipped'));
			},
			'calendar.failed'
		);

	function record(event = null) {
		planned = event;
		recordOpen = true;
	}

	function stopLabel(meeting) {
		if (meeting.phase === 'recording') return 'meetings.stop';
		if (meeting.phase === 'failed') return 'meetings.dismiss';
		return meeting.calendar && meeting.phase === 'scheduled' ? 'calendar.skip' : 'meetings.cancel';
	}

	function hint(calendar) {
		if (!calendar?.available) return state?.enabled ? '' : 'settings.noAttendee';
		if (!calendar.connected) return 'agenda.notConnected';
		if (calendar.settings.paused) return 'agenda.paused';
		return calendar.settings.category ? 'agenda.category' : 'agenda.noCategory';
	}
</script>

<ModalRecordMeeting bind:open={recordOpen} {planned} on:sent={refresh} />

<div class="max-w-4xl space-y-8">
	<PageTitle title={formatLongDay(now, $locale)}>
		{#if state?.enabled}
			<Button variant="secondary" on:click={() => record()}>
				<Link size={17} />
				{$_('meetings.record')}
			</Button>
		{/if}
		<Button disabled={!$serviceAvailable || $uploadProgress > 0} on:click={() => dialog.set({ name: 'transcribe' })}>
			<Upload size={17} />
			{$_('home.newTranscription')}
		</Button>
	</PageTitle>

	{#if failed}
		<Banner retryLabel={$_('common.refresh')} on:click={refresh}>{$_('agenda.loadFailed')}</Banner>
	{/if}
	{#if calendar?.error}
		<Banner variant="warning">
			<strong class="text-warn">{$_('agenda.calendarError')}</strong>
			<span class="whitespace-pre-line">{calendar.error}</span>
			<a href="/settings" class="font-semibold underline">{$_('settings.title')}</a>
		</Banner>
	{/if}

	{#each days as { day, rows }, index (+day)}
		<section>
			{#if index}<h2 class="mb-3 text-xl font-semibold">{formatDay(day, $locale)}</h2>{/if}
			<ul>
				{#each rows as row (row.kind + row.id)}
					<li class="flex flex-wrap items-center gap-x-5 gap-y-2 border-t border-border py-4">
						<span class="w-14 shrink-0 self-start text-lg font-semibold tabular-nums {row.kind === 'skipped' ? 'text-muted-foreground' : ''}">
							{formatTime(row.at, $locale)}
						</span>
						<div class="min-w-0 flex-1 basis-52">
							<p class="break-words text-lg font-semibold {row.kind === 'skipped' ? 'text-muted-foreground' : ''}">
								{row.title}
							</p>
							{#if row.kind === 'recording'}
								{@const kind = recordingState(row.tr)}
								<p class={kind === 'failed' ? 'font-semibold text-warn' : 'text-muted-foreground'}>
									{$_(`recordings.state.${kind}`, { values: { percent: Math.round((row.tr.progress ?? 0) * 100) } })}
								</p>
							{:else if row.kind === 'unlinked'}
								<p class="text-warn">{$_('calendar.noLink')}</p>
							{:else if row.kind === 'skipped'}
								<p class="text-muted-foreground">{$_('calendar.skipped')}</p>
							{:else}
								{@const m = row.meeting}
								<p
									class={m.phase === 'recording'
										? 'font-semibold text-live'
										: ['waiting', 'failed'].includes(m.phase)
										? 'text-warn'
										: 'text-muted-foreground'}
									role="status"
								>
									{$_(`meetings.phase.${m.phase}`)}
								</p>
								{#if m.phase === 'scheduled' && m.calendar === 'kept'}
									<p class="text-warn">{$_('calendar.kept')}</p>
								{/if}
								{#if m.notice === 'not_announced'}
									<p class="text-warn">{$_('settings.notAnnounced')}</p>
								{/if}
								{#if m.error}<p class="break-words text-warn">{m.error}</p>{/if}
							{/if}
						</div>
						{#if row.kind === 'recording' && row.tr.status === 2}
							{@const kind = recordingState(row.tr)}
							<Button variant="secondary" href="/read/{row.id}{kind === 'names' ? '?names' : ''}">
								{$_(kind === 'summary' ? 'agenda.readSummary' : kind === 'names' ? 'reader.renameSpeakers' : 'transcription.actions.read')}
							</Button>
						{:else if row.kind === 'unlinked'}
							<Button variant="secondary" on:click={() => record({ title: row.title, start: row.start })}>
								{$_('agenda.addLink')}
							</Button>
						{:else if row.kind === 'skipped'}
							<Button variant="secondary" disabled={busy[row.id]} on:click={() => unskip(row.id)}>
								{$_('calendar.unskip')}
							</Button>
						{:else if row.kind === 'meeting' && row.meeting.phase !== 'finishing'}
							<Button
								variant={row.meeting.phase === 'recording' ? 'danger' : 'secondary'}
								disabled={busy[row.id]}
								on:click={() => stop(row.meeting)}
							>
								{$_(stopLabel(row.meeting))}
							</Button>
						{/if}
					</li>
				{:else}
					{#if state}<li class="border-t border-border py-4 text-muted-foreground">{$_('agenda.empty')}</li>{/if}
				{/each}
			</ul>
		</section>
	{/each}

	{#if state && calendar && hint(calendar)}
		<p class="text-[0.9375rem] text-muted-foreground">
			{$_(hint(calendar), { values: { category: calendar.settings.category } })}
			{#if calendar.available}
				<a href="/settings" class="font-semibold text-foreground underline">{$_('settings.title')}</a>
			{/if}
		</p>
	{/if}
</div>
