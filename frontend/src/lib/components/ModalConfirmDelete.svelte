<script>
	import { tick } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { goto } from '$app/navigation';
	import { page } from '$app/stores';
	import { recordingTitle } from '$lib/recordings';
	import { editorDirty, pendingDelete } from '$lib/stores';
	import { deleteTranscription } from '$lib/utils.js';
	import Modal from './ui/Modal.svelte';
	import Button from './ui/Button.svelte';

	// Opened by requestDelete(tr) from any page; closing clears the request.
	let open = false;
	let deleting = false;
	let buttons;

	$: tr = $pendingDelete;
	$: if (tr) show();

	async function show() {
		open = true;
		await tick();
		buttons?.lastElementChild?.focus();
	}

	async function confirm() {
		if (!tr || deleting) return;
		deleting = true;
		try {
			await deleteTranscription(tr.id);
			toast.success($_('modals.delete.toasts.success'));
			if ($page.params.id === tr.id) {
				editorDirty.set(false);
				goto('/recordings');
			}
		} catch (error) {
			console.error('Error deleting transcription:', error);
			toast.error($_('modals.delete.toasts.error'));
		} finally {
			deleting = false;
			open = false;
			pendingDelete.set(null);
		}
	}
</script>

<Modal
	bind:open
	size="sm"
	label={$_('modals.delete.title')}
	let:close
	on:close={() => pendingDelete.set(null)}
>
	<div class="space-y-3 p-7">
		<h2 class="text-2xl font-bold tracking-tight">{$_('modals.delete.title')}</h2>
		<p class="break-words font-semibold">{tr ? recordingTitle(tr) : ''}</p>
		<p>{$_('modals.delete.message')}</p>
		<div bind:this={buttons} class="flex flex-wrap justify-end gap-3 pt-2">
			<Button variant="secondary" on:click={close} disabled={deleting}>{$_('common.cancel')}</Button>
			<Button variant="danger" on:click={confirm} disabled={deleting}>{$_('common.delete')}</Button>
		</div>
	</div>
</Modal>
