import { redirect } from '@sveltejs/kit';

// The search used to be on this page, and may be bookmarked.
export function load({ url }) {
	const query = url.searchParams.get('q');
	if (query) throw redirect(308, `/recordings?q=${encodeURIComponent(query)}`);
}
