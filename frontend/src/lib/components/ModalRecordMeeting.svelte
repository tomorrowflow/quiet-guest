<script>
	import { createEventDispatcher } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { DEVICE, loadDefaults, withDefaults } from '$lib/defaults';
	import { MEETING_LANGUAGES, MODEL_GROUPS, languagesFor, modelLabel } from '$lib/models';
	import { CLIENT_API_HOST } from '$lib/utils';
	import Button from './ui/Button.svelte';
	import IconButton from './ui/IconButton.svelte';
	import Input from './ui/Input.svelte';
	import Modal from './ui/Modal.svelte';
	import Select from './ui/Select.svelte';
	import { X } from 'lucide-svelte';

	export let open = false;
	export let planned = null; // {title, start}: a meeting in the calendar that has no link

	const dispatch = createEventDispatcher();

	let form = { ...withDefaults(null), link: '', title: '', joinAt: '' };
	let sending = false;
	$: languages = MEETING_LANGUAGES.filter((l) => languagesFor(form.modelSize).includes(l));
	$: keepKnown(languages);
	function keepKnown(list) {
		if (!list.includes(form.language)) form.language = list[0];
	}

	let wasOpen = false;
	$: if (open !== wasOpen) {
		wasOpen = open;
		if (open) prepare();
	}

	async function prepare() {
		const start = planned ? new Date(planned.start) : null;
		form = { ...form, link: '', title: planned?.title ?? '', joinAt: start ? localInput(start) : '' };
		form = { ...form, ...(await loadDefaults()) };
	}

	// The value of a datetime-local field
	const localInput = (date) =>
		new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);

	async function send() {
		if (sending) return;
		sending = true;
		try {
			const res = await fetch(`${CLIENT_API_HOST}/api/meetings`, {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({
					url: form.link.trim(),
					title: form.title.trim() || $_('meetings.untitled'),
					botName: form.botName,
					// A meeting that has already started is joined now.
					joinAt:
						form.joinAt && new Date(form.joinAt) > new Date()
							? new Date(form.joinAt).toISOString()
							: null,
					language: form.language,
					modelSize: form.modelSize,
					device: DEVICE
				})
			});
			if (!res.ok) throw new Error(await res.text());
			open = false;
			dispatch('sent');
		} catch (err) {
			toast.error(`${$_('meetings.sendFailed')}: ${err.message}`);
		} finally {
			sending = false;
		}
	}
</script>

<Modal bind:open size="md" label={$_('meetings.record')} let:close>
	<form class="space-y-4 p-7" on:submit|preventDefault={send}>
		<div class="flex items-center justify-between gap-4">
			<h2 class="text-2xl font-bold tracking-tight">{$_('meetings.record')}</h2>
			<IconButton title={$_('common.close')} on:click={close}><X size={18} /></IconButton>
		</div>
		<div class="space-y-1.5">
			<label class="text-sm font-semibold" for="meeting-link">{$_('meetings.link')}</label>
			<Input id="meeting-link" type="url" required bind:value={form.link} placeholder={$_('meetings.linkPlaceholder')} />
		</div>
		<div class="space-y-1.5">
			<label class="text-sm font-semibold" for="meeting-title">{$_('meetings.title')}</label>
			<Input id="meeting-title" maxlength="120" bind:value={form.title} placeholder={$_('meetings.titlePlaceholder')} />
		</div>
		<div class="space-y-1.5">
			<label class="text-sm font-semibold" for="meeting-time">{$_('meetings.joinAt')}</label>
			<Input id="meeting-time" type="datetime-local" bind:value={form.joinAt} />
			<p class="text-sm text-muted-foreground">{$_('meetings.joinNow')}</p>
		</div>
		<details>
			<summary class="cursor-pointer py-2.5 font-semibold">{$_('meetings.more')}</summary>
			<div class="space-y-4 pt-2">
				<div class="space-y-1.5">
					<label class="text-sm font-semibold" for="meeting-bot">{$_('meetings.botName')}</label>
					<Input id="meeting-bot" maxlength="60" bind:value={form.botName} />
				</div>
				<div class="grid gap-4 sm:grid-cols-2">
					<div class="space-y-1.5">
						<label class="text-sm font-semibold" for="meeting-language">{$_('meetings.language')}</label>
						<Select id="meeting-language" bind:value={form.language}>
							{#each languages as l}<option value={l}>{l}</option>{/each}
						</Select>
					</div>
					<div class="space-y-1.5">
						<label class="text-sm font-semibold" for="meeting-model">{$_('modals.transcription.whisperModel')}</label>
						<Select id="meeting-model" bind:value={form.modelSize}>
							{#each MODEL_GROUPS as group}
								<optgroup label={group.name}>
									{#each group.models as m}<option value={m}>{modelLabel(m)}</option>{/each}
								</optgroup>
							{/each}
						</Select>
					</div>
				</div>
			</div>
		</details>
		<p class="rounded-lg border border-warn px-4 py-3">{$_('meetings.notice')}</p>
		<div class="flex justify-end gap-3">
			<Button variant="secondary" on:click={close}>{$_('common.cancel')}</Button>
			<Button type="submit" disabled={sending || !form.link.trim()}>{$_('meetings.send')}</Button>
		</div>
	</form>
</Modal>
