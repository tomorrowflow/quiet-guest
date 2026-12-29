<script>
	import toast from 'svelte-french-toast';
	import { renameTranscription } from '$lib/utils.js';
	import { _ } from 'svelte-i18n';
	import Input from './ui/Input.svelte';
	import Modal from './ui/Modal.svelte';
	import Button from './ui/Button.svelte';
	import IconButton from './ui/IconButton.svelte';
	import { X } from 'lucide-svelte';

	export let open = false;
	export let tr; // transcription object passed from parent

	let newFileName = '';
	let isSubmitting = false;
	let wasOpen = false;

	const ENDING = /\.[a-z0-9]{2,4}$/i;

	$: fullName = tr?.fileName.split('_WHSHPR_')[1] ?? '';
	$: fileExtension = fullName.match(ENDING)?.[0] ?? '';
	$: originalName = fullName.slice(0, fullName.length - fileExtension.length);
	$: if (open !== wasOpen) {
		wasOpen = open;
		if (open) newFileName = originalName;
	}

	$: canSubmit = newFileName.trim() && newFileName.trim() !== originalName;

	async function handleSubmit() {
		if (!canSubmit) return;
		isSubmitting = true;
		try {
			const fullNewFileName = newFileName.trim() + fileExtension;
			await renameTranscription(tr.id, fullNewFileName);
			toast.success($_('modals.rename.toasts.success'));
			open = false;
		} catch (error) {
			console.error('Error renaming file:', error);
			toast.error($_('modals.rename.toasts.error'));
		} finally {
			isSubmitting = false;
		}
	}
</script>

<Modal bind:open size="md" label={$_('modals.rename.title')} let:close>
	<div class="space-y-5 p-7">
		<div class="flex items-start justify-between gap-4">
			<h2 class="text-2xl font-bold tracking-tight">{$_('modals.rename.title')}</h2>
			<IconButton title={$_('common.close')} on:click={close}><X size={18} /></IconButton>
		</div>

		{#if tr}
			<form class="space-y-5" on:submit|preventDefault={handleSubmit}>
				<div class="space-y-1.5">
					<label for="renameInput" class="text-sm font-semibold">{$_('modals.rename.newFileName')}</label>
					<!-- svelte-ignore a11y-autofocus -->
					<Input id="renameInput" bind:value={newFileName} autofocus />
				</div>
				<div class="flex flex-wrap justify-end gap-2.5">
					<Button variant="secondary" on:click={close}>{$_('common.cancel')}</Button>
					<Button type="submit" disabled={!canSubmit || isSubmitting}>{$_('common.save')}</Button>
				</div>
			</form>
		{/if}
	</div>
</Modal>
