<script>
	// The round table with three people and the quiet guest, see static/favicon.svg.
	export let size = 22;
</script>

<svg width={size} height={size} viewBox="0 0 100 100" aria-hidden="true" class="shrink-0">
	<g fill="currentColor">
		<circle cx="50" cy="50" r="26.5" />
		<rect x="33.5" y="0" width="33" height="15.5" rx="6.2" />
		<rect x="0" y="33.5" width="15.5" height="33" rx="6.2" />
		<rect x="33.5" y="84.5" width="33" height="15.5" rx="6.2" />
	</g>
	<rect x="84.5" y="33.5" width="15.5" height="33" rx="6.2" fill="var(--live)" />
</svg>
