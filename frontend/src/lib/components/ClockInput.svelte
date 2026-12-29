<script>
	import Input from './ui/Input.svelte';

	// A time in a recording as minutes, seconds and hundredths: 1:04.25
	export let value; // seconds
	export let label;
	export let onChange; // (seconds) => void
	export let onFocus = null; // () => void

	const pad = (number) => String(number).padStart(2, '0');

	function format(seconds) {
		const total = Math.round((seconds || 0) * 100);
		return `${Math.floor(total / 6000)}:${pad(Math.floor(total / 100) % 60)}.${pad(total % 100)}`;
	}

	// Also understands plain seconds and 1:02:03.
	function parse(text) {
		const parts = text.trim().replace(',', '.').split(':');
		if (parts.length > 3 || !parts.every((part) => /^\d+(\.\d+)?$/.test(part))) return NaN;
		return parts.reduce((sum, part) => sum * 60 + Number(part), 0);
	}

	let text = '';
	$: text = format(value);

	function commit() {
		const seconds = parse(text);
		if (!Number.isNaN(seconds) && format(seconds) !== format(value)) onChange(seconds);
		else text = format(value);
	}
</script>

<Input
	class="!w-24 tabular-nums"
	inputmode="decimal"
	aria-label={label}
	title={label}
	bind:value={text}
	on:change={commit}
	on:focus={onFocus}
	on:keydown={(e) => e.key === 'Enter' && commit()}
/>
