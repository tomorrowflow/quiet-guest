<script>
	import { recordingTitle } from '$lib/recordings';
	import { uploadJSON } from '$lib/utils';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import Modal from './ui/Modal.svelte';
	import Button from './ui/Button.svelte';
	import IconButton from './ui/IconButton.svelte';
	import Spinner from './ui/Spinner.svelte';
	import { X } from 'lucide-svelte';

	export let open = false;
	export let tr;

	let fileInput;
	let selectedFile = null;
	let uploading = false;

	function handleFileSelect(event) {
		const file = event.target.files[0];
		if (file) {
			if (file.type !== 'application/json' && !file.name.endsWith('.json')) {
				toast.error($_('modals.upload.toasts.invalidFile'));
				return;
			}
			selectedFile = file;
		}
	}

	async function handleUpload() {
		if (!selectedFile || !tr) {
			toast.error($_('modals.upload.toasts.noFile'));
			return;
		}

		uploading = true;

		try {
			const fileContent = await selectedFile.text();
			const jsonData = JSON.parse(fileContent);
			const result = await uploadJSON(tr.id, jsonData);

			if (result.noChanges) {
				toast($_('modals.upload.toasts.noChanges'));
			} else {
				toast.success($_('modals.upload.toasts.success'));
				clearFile();
				open = false;
			}
		} catch (error) {
			console.error('Upload error:', error);
			if (error instanceof SyntaxError) {
				toast.error($_('modals.upload.toasts.invalidFormat'));
			} else {
				toast.error(error.message || $_('modals.upload.toasts.failed'));
			}
		} finally {
			uploading = false;
		}
	}

	function clearFile() {
		selectedFile = null;
		if (fileInput) fileInput.value = '';
	}
</script>

<Modal bind:open size="md" label={$_('modals.upload.title')} let:close>
	<div class="space-y-5 p-7">
		<div class="flex items-start justify-between gap-4">
			<h2 class="text-2xl font-bold tracking-tight">{$_('modals.upload.title')}</h2>
			<IconButton title={$_('common.close')} on:click={close}><X size={18} /></IconButton>
		</div>

		{#if tr}
			<p>{$_('modals.upload.description', { values: { title: recordingTitle(tr) } })}</p>

			<div class="flex flex-wrap items-center gap-3">
				<Button variant="secondary" disabled={uploading} on:click={() => fileInput.click()}>
					{$_('modals.upload.selectFile')}
				</Button>
				{#if selectedFile}<span class="min-w-0 break-all">{selectedFile.name}</span>{/if}
			</div>
			<input
				bind:this={fileInput}
				type="file"
				accept=".json,application/json"
				aria-label={$_('modals.upload.selectFile')}
				on:change={handleFileSelect}
				class="hidden"
				disabled={uploading}
			/>

			<div class="flex flex-wrap justify-end gap-2.5">
				<Button variant="secondary" on:click={close}>{$_('common.cancel')}</Button>
				<Button on:click={handleUpload} disabled={!selectedFile || uploading}>
					{#if uploading}<Spinner size={16} />{/if}
					{$_('modals.upload.upload')}
				</Button>
			</div>
		{/if}
	</div>
</Modal>
