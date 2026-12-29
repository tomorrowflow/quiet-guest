<script>
	import { onMount } from 'svelte';
	import toast from 'svelte-french-toast';
	import { _ } from 'svelte-i18n';
	import { formatPosition } from '$lib/dates';
	import { recordingDate, recordingTitle } from '$lib/recordings';
	import { CLIENT_API_HOST, saveActionItems } from '$lib/utils';
	import Banner from '$lib/components/ui/Banner.svelte';
	import Checkbox from '$lib/components/ui/Checkbox.svelte';
	import PageTitle from '$lib/components/ui/PageTitle.svelte';
	import Select from '$lib/components/ui/Select.svelte';
	import Spinner from '$lib/components/ui/Spinner.svelte';
	import Switch from '$lib/components/ui/Switch.svelte';

	const EVERYONE = '';
	const NOBODY = '\u0000'; // tasks without a name

	let lists = null; // the tasks of each recording, see GET /api/tasks
	let failed = false;
	let owner = EVERYONE;
	let withDone = false;
	let saving = {}; // recordings being saved, by id
	let ticked = {}; // stay in the list until it is loaded again

	onMount(() => {
		owner = localStorage.getItem('tasks-of') ?? EVERYONE;
		load();
	});

	async function load() {
		failed = false;
		try {
			const res = await fetch(`${CLIENT_API_HOST}/api/tasks`);
			if (!res.ok) throw new Error(await res.text());
			lists = (await res.json()).sort((a, b) => recordingDate(b) - recordingDate(a));
			ticked = {};
		} catch (err) {
			console.error('Could not load the tasks:', err);
			failed = true;
		}
	}

	$: tasks = (lists ?? []).flatMap((list) =>
		list.items.map((item, index) => ({ ...item, index, list, key: `${list.id}-${index}` }))
	);
	$: owners = [...new Set(tasks.map((task) => task.owner).filter(Boolean))].sort((a, b) => a.localeCompare(b));
	$: shown = tasks.filter(
		(task) =>
			(withDone || !task.done || ticked[task.key]) &&
			(owner === EVERYONE || task.owner === (owner === NOBODY ? '' : owner))
	);

	async function tick(task, done) {
		const { id, summaryId, items } = task.list;
		const show = (value) =>
			(lists = lists.map((list) =>
				list.id === id
					? { ...list, items: list.items.map((item, i) => (i === task.index ? { ...item, done: value } : item)) }
					: list
			));
		saving = { ...saving, [id]: true };
		ticked = { ...ticked, [task.key]: true };
		show(done);
		try {
			await saveActionItems(id, summaryId, items.map((item, i) => (i === task.index ? { ...item, done } : item)));
		} catch (err) {
			console.error(err);
			show(!done);
			toast.error($_('reader.summary.saveFailed'));
			load(); // the summary may have been written again
		} finally {
			saving = { ...saving, [id]: false };
		}
	}
</script>

<div class="max-w-4xl space-y-6">
	<PageTitle title={$_('nav.tasks')}>
		<Switch bind:checked={withDone} label={$_('tasks.withDone')} />
		<Select
			class="min-w-40"
			aria-label={$_('tasks.of')}
			bind:value={owner}
			on:change={() => localStorage.setItem('tasks-of', owner)}
		>
			<option value={EVERYONE}>{$_('tasks.everyone')}</option>
			{#each owners as name (name)}<option value={name}>{name}</option>{/each}
			{#if owner !== EVERYONE && owner !== NOBODY && !owners.includes(owner)}
				<option value={owner}>{owner}</option>
			{/if}
			<option value={NOBODY}>{$_('tasks.nobody')}</option>
		</Select>
	</PageTitle>

	{#if failed}
		<Banner retryLabel={$_('common.refresh')} on:click={load}>{$_('tasks.loadFailed')}</Banner>
	{:else if !lists}
		<div class="flex justify-center py-20 text-muted-foreground"><Spinner size={32} /></div>
	{:else}
		<ul>
			{#each shown as task (task.key)}
				<li class="flex flex-wrap items-start gap-x-6 gap-y-1 border-t border-border py-4">
					<!-- svelte-ignore a11y-label-has-associated-control -->
					<label class="flex min-w-0 flex-1 basis-72 cursor-pointer gap-3.5">
						<Checkbox
							class="mt-1"
							checked={task.done}
							disabled={saving[task.list.id]}
							on:change={(e) => tick(task, e.currentTarget.checked)}
						/>
						<span class="min-w-0">
							<span class="block text-lg font-semibold {task.done ? 'text-muted-foreground line-through' : ''}">
								{task.task}
							</span>
							<span class="block text-[0.9375rem] text-muted-foreground">
								{[task.owner || $_('tasks.nobody'), task.due].filter(Boolean).join(', ')}
							</span>
							{#if !task.quote}
								<span class="block text-[0.9375rem] text-warn">{$_('reader.summary.unverified')}</span>
							{/if}
						</span>
					</label>
					<a
						class="py-0.5 text-[0.9375rem] underline-offset-4 hover:underline max-sm:pl-9"
						href="/read/{task.list.id}{task.start === undefined ? '' : `?t=${task.start}`}"
					>
						{recordingTitle(task.list)}{#if task.start !== undefined},
							<span class="tabular-nums text-live underline">{formatPosition(task.start)}</span>{/if}
					</a>
				</li>
			{:else}
				<li class="border-t border-border py-5 text-muted-foreground">
					{$_(tasks.length ? 'tasks.noneOpen' : 'tasks.empty')}
				</li>
			{/each}
		</ul>
	{/if}
</div>
