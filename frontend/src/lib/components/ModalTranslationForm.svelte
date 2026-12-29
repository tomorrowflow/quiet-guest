<script>
	import toast from 'svelte-french-toast';
	import { CLIENT_API_HOST } from '$lib/utils';
	import { _, locale } from 'svelte-i18n';
	import { getTargetLanguageOptions } from '$lib/languages.js';
	import Modal from './ui/Modal.svelte';
	import Button from './ui/Button.svelte';
	import IconButton from './ui/IconButton.svelte';
	import Select from './ui/Select.svelte';
	import Spinner from './ui/Spinner.svelte';
	import { X } from 'lucide-svelte';

	export let open = false;
	export let tr;
	export let availableLanguages;
	export let languagesLoading = false;
	let targetLanguage = null;

	$: sourceLanguage = tr?.result?.language;
	$: targetOptions = getTargetLanguageOptions(
		availableLanguages,
		sourceLanguage,
		$locale || 'en'
	);

	$: if (open && tr && targetOptions.length) {
		if (!targetLanguage || !targetOptions.some((o) => o.code === targetLanguage)) {
			targetLanguage =
				targetOptions.find((o) => o.code === 'en')?.code ?? targetOptions[0].code;
		}
	}

	$: if (!open) {
		targetLanguage = null;
	}

	const handleTranslate = (id) => {
		if (!targetLanguage) return;

		open = false;
		toast.success($_('modals.translation.toasts.started'));

		const url = `${CLIENT_API_HOST}/api/translate/${id}/${targetLanguage}`;
		fetch(url)
			.then((res) => {
				if (!res.ok) throw new Error(`Error: ${res.status}`);
			})
			.catch((error) => {
				console.error(error);
				toast.error($_('modals.translation.toasts.error'));
			});
	};
</script>

<Modal bind:open size="sm" label={$_('modals.translation.title')} let:close>
	<div class="space-y-5 p-7">
		<div class="flex items-start justify-between gap-4">
			<h2 class="text-2xl font-bold tracking-tight">{$_('modals.translation.title')}</h2>
			<IconButton title={$_('common.close')} on:click={close}><X size={18} /></IconButton>
		</div>

		{#if tr}
			{#if languagesLoading}
				<div class="flex items-center justify-center py-10 text-muted-foreground">
					<Spinner size={22} />
				</div>
			{:else if targetOptions.length === 0}
				<p class="text-muted-foreground text-[0.9375rem] leading-relaxed">
					{$_('modals.translation.noLanguagesAvailable')}
				</p>
			{:else}
				<label
					for="targetLan"
					class="mb-1.5 block text-sm font-semibold"
				>
					{$_('modals.translation.targetLanguage')}
				</label>
				<Select id="targetLan" bind:value={targetLanguage}>
					{#each targetOptions as option (option.code)}
						<option value={option.code}>{option.label}</option>
					{/each}
				</Select>

				<Button
					class="mt-6 w-full"
					disabled={!targetLanguage}
					on:click={() => handleTranslate(tr.id)}
				>
					{$_('modals.translation.translate')}
				</Button>
			{/if}
		{/if}
	</div>
</Modal>
