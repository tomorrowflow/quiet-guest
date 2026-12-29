<script>
	import { _ } from 'svelte-i18n';
	import { Pause, Play } from 'lucide-svelte';
	import { formatPosition } from '$lib/dates';
	import MediaStatus from './MediaStatus.svelte';
	import Button from './ui/Button.svelte';
	import Select from './ui/Select.svelte';
	import Spinner from './ui/Spinner.svelte';

	// The controls of the player, at the bottom of the page. The media element itself
	// belongs to the page.
	export let paused = true;
	export let waiting = false;
	export let time = 0;
	export let duration = 0;
	export let error = '';
	export let status = null; // see resilientMedia
	export let onToggle; // () => void
	export let onSeek; // (time) => void
	export let onRate; // (rate) => void
	export let height = 0; // out

	const STEP = 10; // seconds
	const RATES = [0.5, 0.75, 1, 1.25, 1.5, 2];
	let rate = 1;

	const step = (seconds) => onSeek(Math.min(Math.max(0, time + seconds), duration || Infinity));
</script>

<div
	bind:offsetHeight={height}
	class="pointer-events-none fixed inset-x-0 bottom-0 z-20 px-4 pb-4 sm:px-8 lg:left-[var(--nav)] lg:px-10"
>
	<div class="pointer-events-auto max-w-6xl rounded-xl border border-border bg-card px-3.5 py-2.5 shadow-lg">
		{#if error}
			<p class="break-words py-1.5 text-warn" role="alert">{error}</p>
		{:else}
			<div class="flex flex-wrap items-center gap-x-1 gap-y-1 sm:gap-x-2.5">
				<Button
					class="!px-3"
					title={$_(paused ? 'reader.play' : 'reader.pause')}
					aria-label={$_(paused ? 'reader.play' : 'reader.pause')}
					on:click={onToggle}
				>
					{#if waiting}<Spinner size={18} />{:else if paused}<Play size={18} />{:else}<Pause size={18} />{/if}
				</Button>
				<Button variant="ghost" class="!px-1.5 sm:!px-2" on:click={() => step(-STEP)}>−{STEP} s</Button>
				<Button variant="ghost" class="!px-1.5 sm:!px-2" on:click={() => step(STEP)}>+{STEP} s</Button>
				<span class="tabular-nums">{formatPosition(time)}</span>
				<input
					type="range"
					class="min-w-0 flex-1 accent-[var(--primary)] max-sm:order-first max-sm:basis-full"
					min="0"
					max={duration || 1}
					step="0.1"
					aria-label={$_('reader.seek')}
					aria-valuetext={formatPosition(time)}
					disabled={!duration}
					value={time}
					on:input={(e) => onSeek(Number(e.currentTarget.value))}
				/>
				<span class="tabular-nums text-muted-foreground max-sm:hidden">{formatPosition(duration)}</span>
				<span class="flex-1 sm:hidden" />
				<slot />
				<Select
					class="!w-[4.75rem] !pr-7 sm:!w-[5.5rem]"
					aria-label={$_('player.speed')}
					bind:value={rate}
					on:change={() => onRate(rate)}
				>
					{#each RATES as r}<option value={r}>{r}×</option>{/each}
				</Select>
			</div>
			<MediaStatus {status} />
		{/if}
	</div>
</div>
