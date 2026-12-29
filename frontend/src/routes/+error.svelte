<script>
	import { _ } from 'svelte-i18n';
	import { page } from '$app/stores';
	import Button from '$lib/components/ui/Button.svelte';
	import PageTitle from '$lib/components/ui/PageTitle.svelte';
</script>

<div class="max-w-4xl space-y-6">
	<PageTitle title={$_($page.status === 404 ? 'error.notFound' : 'error.failed')} />
	<Button href="/recordings">{$_('nav.recordings')}</Button>
</div>
