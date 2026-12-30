<script>
	import '../app.css';
	import { onMount } from 'svelte';
	import { Toaster } from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { AudioLines, BookA, CalendarDays, ListTodo, SlidersHorizontal } from 'lucide-svelte';
	import { page } from '$app/stores';
	import { checkService, follow, languages, serviceAvailable } from '$lib/live';
	import { dialog, uploadProgress } from '$lib/stores';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import ModalConfirmDelete from '$lib/components/ModalConfirmDelete.svelte';
	import ModalDownloadOptions from '$lib/components/ModalDownloadOptions.svelte';
	import ModalRenameFile from '$lib/components/ModalRenameFile.svelte';
	import ModalTranscriptionForm from '$lib/components/ModalTranscriptionForm.svelte';
	import ModalTranslationForm from '$lib/components/ModalTranslationForm.svelte';
	import ModalUploadJSON from '$lib/components/ModalUploadJSON.svelte';
	import Banner from '$lib/components/ui/Banner.svelte';
	import Logo from '$lib/components/ui/Logo.svelte';

	const PAGES = [
		{ href: '/', label: 'nav.meetings', icon: CalendarDays, paths: [] },
		{ href: '/recordings', label: 'nav.recordings', icon: AudioLines, paths: ['/read/', '/editor/'] },
		{ href: '/tasks', label: 'nav.tasks', icon: ListTodo, paths: [] },
		{ href: '/dictionary', label: 'glossary.title', icon: BookA, paths: [] },
		{ href: '/settings', label: 'settings.title', icon: SlidersHorizontal, paths: [] }
	];

	// The address ends with a slash if the server redirected to it.
	$: path = $page.url.pathname.replace(/(.)\/$/, '$1');
	const isCurrent = (item, path) =>
		path === item.href || item.paths.some((start) => path.startsWith(start));

	onMount(follow);

	// The dialogs keep what they were opened for while they fade out.
	let open = {};
	let subject = null;
	let format = null; // suggested for the export
	$: if ($dialog) {
		subject = $dialog.tr ?? null;
		format = $dialog.format ?? null;
		open = { [$dialog.name]: true };
		dialog.set(null);
	}
</script>

<Toaster
	toastOptions={{
		style:
			'background: var(--foreground); color: var(--background); border-radius: var(--radius); font-weight: 600;'
	}}
/>
<ModalDownloadOptions bind:open={open.export} tr={subject} preferredFormat={format} />
<ModalRenameFile bind:open={open.rename} tr={subject} />
<ModalUploadJSON bind:open={open.json} tr={subject} />
<ModalTranslationForm bind:open={open.translate} tr={subject} availableLanguages={$languages} />
<ModalTranscriptionForm bind:open={open.transcribe} />
<ModalConfirmDelete />
<ConfirmDialog />

<nav
	aria-label={$_('nav.label')}
	class="border-b border-border px-2 py-2 lg:fixed lg:inset-y-0 lg:left-0 lg:w-[var(--nav)] lg:overflow-y-auto lg:border-b-0 lg:border-r lg:px-4 lg:py-6"
>
	<a href="/" class="mb-5 hidden items-center gap-2.5 px-3 text-xl font-bold tracking-tight lg:flex">
		<Logo size={24} />
		Quiet Guest
	</a>
	<ul class="grid grid-cols-5 gap-1 lg:grid-cols-1">
		{#each PAGES as item (item.href)}
			<li>
				<a
					href={item.href}
					aria-current={isCurrent(item, path) ? 'page' : undefined}
					class="flex min-h-11 flex-col items-center justify-center gap-0.5 rounded-lg py-1 text-xs tracking-tight font-semibold transition-colors lg:flex-row lg:justify-start lg:gap-2.5 lg:px-3 lg:text-[0.9375rem] lg:tracking-normal {isCurrent(
						item,
						path
					)
						? 'bg-primary text-primary-foreground'
						: 'hover:bg-secondary'}"
				>
					<svelte:component this={item.icon} size={18} class="shrink-0" />
					<span class="max-w-full truncate">{$_(item.label)}</span>
				</a>
			</li>
		{/each}
	</ul>
</nav>

<main class="px-4 py-6 sm:px-8 lg:ml-[var(--nav)] lg:px-10 lg:py-9">
	{#if !$serviceAvailable}
		<div class="mb-6 max-w-4xl">
			<Banner variant="warning" retryLabel={$_('common.refresh')} on:click={checkService}>
				<strong class="text-warn">{$_('service.unavailable')}</strong>
				{$_('service.hint')}
			</Banner>
		</div>
	{/if}
	{#if $uploadProgress > 0}
		<div class="mb-6 max-w-4xl space-y-2" role="status">
			<p class="font-semibold">{$_('common.uploading')} {$uploadProgress} %</p>
			<div class="h-2 overflow-hidden rounded-full bg-secondary">
				<div class="h-full bg-primary transition-[width]" style="width: {$uploadProgress}%" />
			</div>
		</div>
	{/if}
	<slot />
</main>
