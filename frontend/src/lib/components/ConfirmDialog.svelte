<script>
	import { tick } from 'svelte';
	import { _ } from 'svelte-i18n';
	import { question } from '$lib/confirm';
	import Button from './ui/Button.svelte';
	import Modal from './ui/Modal.svelte';

	let open = false;
	let buttons;

	$: if ($question) show();

	async function show() {
		open = true;
		await tick();
		buttons?.lastElementChild?.focus();
	}

	function answer(value) {
		const asked = $question;
		open = false;
		question.set(null);
		asked?.answer(value);
	}
</script>

<Modal bind:open size="sm" label={$question?.title} on:close={() => answer(null)}>
	{#if $question}
		<div class="space-y-4 p-7">
			<h2 class="text-2xl font-bold tracking-tight">{$question.title}</h2>
			<p>{$question.text}</p>
			<div bind:this={buttons} class="flex flex-wrap justify-end gap-3 pt-1">
				<Button variant="secondary" on:click={() => answer($question.no ? 'no' : null)}>
					{$question.no ?? $_('common.cancel')}
				</Button>
				<Button variant={$question.danger ? 'danger' : 'primary'} on:click={() => answer('yes')}>
					{$question.yes}
				</Button>
			</div>
		</div>
	{/if}
</Modal>
