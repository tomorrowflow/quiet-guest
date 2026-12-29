<script>
	import { onMount } from 'svelte';
	import toast, { Toaster } from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { ArrowLeft } from 'lucide-svelte';
	import { CLIENT_API_HOST } from '$lib/utils';
	import CalendarSettings from '$lib/components/CalendarSettings.svelte';
	import Banner from '$lib/components/ui/Banner.svelte';
	import Select from '$lib/components/ui/Select.svelte';
	import ThemeToggle from '$lib/components/ui/ThemeToggle.svelte';

	let state = null;
	let error = '';
	let language = '';
	let saving = false;
	$: chosen = state?.announcements.find((a) => a.language === language);

	onMount(load);

	async function request(options = {}) {
		const res = await fetch(`${CLIENT_API_HOST}/api/meetings/settings`, options);
		if (!res.ok) throw new Error(await res.text());
		return res.json();
	}

	async function load() {
		try {
			state = await request();
			language = state.settings.announcement;
			error = '';
		} catch (err) {
			error = err.message;
		}
	}

	async function save() {
		saving = true;
		try {
			state.settings = await request({
				method: 'PUT',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ announcement: language })
			});
			toast.success($_('calendar.saved'));
		} catch (err) {
			language = state.settings.announcement;
			toast.error(`${$_('calendar.failed')}: ${err.message}`);
		} finally {
			saving = false;
		}
	}
</script>

<svelte:head><title>{$_('settings.title')}</title></svelte:head>
<Toaster />

<div class="min-h-screen bg-background">
	<header class="sticky top-0 z-10 border-b border-border/50 bg-card/40 backdrop-blur-sm">
		<div class="mx-auto flex max-w-3xl items-center justify-between gap-4 px-4 py-3">
			<div class="flex min-w-0 items-center gap-3">
				<a
					href="/"
					title={$_('reader.back')}
					aria-label={$_('reader.back')}
					class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-border bg-muted text-muted-foreground transition-all hover:scale-105 hover:bg-secondary hover:text-foreground active:scale-95"
				>
					<ArrowLeft size={15} />
				</a>
				<h1 class="truncate text-[1rem] font-semibold text-foreground">{$_('settings.title')}</h1>
			</div>
			<ThemeToggle />
		</div>
	</header>

	<main class="mx-auto max-w-3xl space-y-5 px-4 py-6">
		{#if error}
			<Banner variant="error" retryLabel={$_('common.refresh')} on:click={load}>{error}</Banner>
		{:else if state && !state.enabled}
			<Banner variant="warning" retryLabel={$_('common.refresh')} on:click={load}>
				{$_('settings.noAttendee')}
			</Banner>
		{:else if state}
			<section class="space-y-4 rounded-xl border border-border bg-card p-5">
				<h2 class="text-[0.95rem] font-semibold text-foreground">{$_('settings.announcement')}</h2>
				<p class="text-[0.8rem] text-muted-foreground">{$_('settings.announcementIntro')}</p>
				<div class="space-y-1.5 text-[0.75rem] text-muted-foreground">
					<label for="announcement">{$_('meetings.language')}</label>
					<Select id="announcement" bind:value={language} disabled={saving} on:change={save}>
						<option value="">{$_('settings.announcementOff')}</option>
						{#each state.announcements as a}
							<option value={a.language}>{$_(`settings.languages.${a.language}`)}</option>
						{/each}
					</Select>
				</div>
				{#if chosen}
					<blockquote lang={chosen.language} class="border-l-2 border-primary/40 pl-3 text-[0.85rem] text-foreground">
						{chosen.text}
					</blockquote>
					{#key chosen.language}
						<!-- svelte-ignore a11y-media-has-caption -->
						<audio
							controls
							preload="none"
							class="w-full"
							aria-label={$_('settings.listen')}
							src="{CLIENT_API_HOST}/api/announcements/{chosen.language}"
						/>
					{/key}
				{/if}
				<p class="text-[0.75rem] text-muted-foreground">{$_('settings.announcementHint')}</p>
			</section>

			<section class="space-y-4 rounded-xl border border-border bg-card p-5">
				<h2 class="text-[0.95rem] font-semibold text-foreground">{$_('calendar.title')}</h2>
				<CalendarSettings />
			</section>
		{/if}
	</main>
</div>
