<script>
	import { onDestroy } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { env } from '$env/dynamic/public';
	import { DEFAULT_MODEL, MODEL_GROUPS, languagesFor, modelLabel } from '$lib/models';
	import { CLIENT_API_HOST } from '$lib/utils';
	import Button from './ui/Button.svelte';
	import Input from './ui/Input.svelte';
	import Modal from './ui/Modal.svelte';
	import Select from './ui/Select.svelte';
	import { CalendarCheck, X } from 'lucide-svelte';

	export let open = false;
	export let languages = []; // that can be chosen for meetings

	const POLL_INTERVAL = 3000;

	let state = null;
	let form = null; // the settings being edited, filled once per opening
	let busy = false;
	let timer;

	$: if (open) start();
	else stop();
	onDestroy(stop);
	$: available = form ? languages.filter((l) => languagesFor(form.modelSize).includes(l)) : [];
	$: fixLanguage(available);

	// Not every model knows every language.
	function fixLanguage(known) {
		if (known.length && !known.includes(form.language)) form.language = known[0];
	}

	function start() {
		if (timer) return;
		timer = setInterval(refresh, POLL_INTERVAL);
		refresh();
	}

	function stop() {
		clearInterval(timer);
		timer = null;
		form = null;
	}

	async function request(path = '', options = {}) {
		const res = await fetch(`${CLIENT_API_HOST}/api/calendar${path}`, options);
		if (!res.ok) throw new Error(await res.text());
		return res;
	}

	async function refresh() {
		try {
			const loaded = await (await request()).json();
			state = loaded;
			if (open && !form && loaded.available) {
				form = {
					category: loaded.settings.category,
					botName: loaded.settings.botName || 'Whishper (recording)',
					language: loaded.settings.language || 'auto',
					modelSize: loaded.settings.modelSize || DEFAULT_MODEL
				};
			}
		} catch (err) {
			console.warn('Could not load the calendar:', err);
		}
	}

	async function run(action) {
		if (busy) return;
		busy = true;
		try {
			await action();
			await refresh();
		} catch (err) {
			toast.error(`${$_('calendar.failed')}: ${err.message}`);
		} finally {
			busy = false;
		}
	}

	const connect = () => run(() => request('/login', { method: 'POST' }));

	function disconnect() {
		if (!confirm($_('calendar.confirmDisconnect'))) return;
		run(() => request('/login', { method: 'DELETE' }));
	}

	const save = () =>
		run(async () => {
			await request('/settings', {
				method: 'PUT',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({
					...form,
					device: env.PUBLIC_WHISHPER_PROFILE == 'gpu' ? 'cuda' : 'cpu'
				})
			});
			toast.success($_('calendar.saved'));
		});
</script>

<Modal bind:open size="md" let:close>
	<div class="flex items-center justify-between border-b border-border px-6 pb-4 pt-5">
		<h3 class="text-[0.95rem] font-semibold text-foreground">{$_('calendar.title')}</h3>
		<button
			type="button"
			on:click={close}
			aria-label={$_('common.close')}
			class="flex h-7 w-7 items-center justify-center rounded-lg text-muted-foreground hover:bg-muted hover:text-foreground"
		>
			<X size={15} />
		</button>
	</div>
	<div class="space-y-5 px-6 py-5 text-[0.75rem] text-muted-foreground">
		<p class="text-[0.8rem]">{$_('calendar.intro')}</p>

		{#if state?.available}
			<div class="space-y-3" role="status">
				{#if state.login}
					<p class="text-[0.8rem] text-foreground">{$_('calendar.enterCode')}</p>
					<p class="select-all font-mono text-lg tracking-widest text-foreground">{state.login.code}</p>
					<a href={state.login.url} target="_blank" rel="noreferrer" class="text-primary underline">{state.login.url}</a>
				{:else if state.connected}
					<p class="text-[0.8rem] text-foreground">
						{$_('calendar.connected')}
						{#if state.checkedAt}
							{$_('calendar.checked', {
								values: { time: new Date(state.checkedAt).toLocaleTimeString() }
							})}
						{/if}
					</p>
				{/if}
				{#if state.error}<p class="whitespace-pre-line text-red-400">{state.error}</p>{/if}
				<div class="flex gap-2">
					{#if !state.login}
						<Button
							size="sm"
							variant={state.connected ? 'secondary' : 'primary'}
							disabled={busy}
							on:click={connect}
						>
							<CalendarCheck size={15} />
							{state.connected ? $_('calendar.reconnect') : $_('calendar.connect')}
						</Button>
					{/if}
					{#if state.connected}
						<Button size="sm" variant="secondary" disabled={busy} on:click={disconnect}>
							{$_('calendar.disconnect')}
						</Button>
					{/if}
				</div>
			</div>
		{/if}

		{#if form && state?.connected}
			<form class="space-y-4 border-t border-border pt-5" on:submit|preventDefault={save}>
				<div class="space-y-1.5">
					<label for="calendar-category">{$_('calendar.category')}</label>
					<Input id="calendar-category" maxlength="255" list="calendar-categories" autocomplete="off" bind:value={form.category} />
					<datalist id="calendar-categories">
						{#each state.categories as category}<option value={category} />{/each}
					</datalist>
					<p class="text-[0.7rem]">{$_('calendar.categoryHint')}</p>
				</div>
				<div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
					<div class="space-y-1.5">
						<label for="calendar-model">{$_('modals.transcription.whisperModel')}</label>
						<Select id="calendar-model" bind:value={form.modelSize}>
							{#each MODEL_GROUPS as group}
								<optgroup label={group.name}>
									{#each group.models as m}<option value={m}>{modelLabel(m)}</option>{/each}
								</optgroup>
							{/each}
						</Select>
					</div>
					<div class="space-y-1.5">
						<label for="calendar-language">{$_('meetings.language')}</label>
						<Select id="calendar-language" bind:value={form.language}>
							{#each available as l}<option value={l}>{l}</option>{/each}
						</Select>
					</div>
				</div>
				<div class="space-y-1.5">
					<label for="calendar-bot">{$_('meetings.botName')}</label>
					<Input id="calendar-bot" maxlength="60" bind:value={form.botName} />
				</div>
				<p class="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[0.78rem] text-foreground">
					{$_('meetings.notice')}
				</p>
				<Button type="submit" disabled={busy}>{$_('calendar.save')}</Button>
			</form>
		{/if}
	</div>
</Modal>
