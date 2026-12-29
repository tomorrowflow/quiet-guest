<script>
	export let title;
	export let text = '';
</script>

<section class="grid gap-x-12 gap-y-5 border-t border-border py-8 md:grid-cols-2">
	<div class="space-y-1.5">
		<h2 class="text-xl font-semibold">{title}</h2>
		<p class="max-w-[42ch] text-muted-foreground">{text}</p>
	</div>
	<div class="min-w-0 space-y-5"><slot /></div>
</section>
