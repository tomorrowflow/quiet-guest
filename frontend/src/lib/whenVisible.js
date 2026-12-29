// Svelte action that calls `onVisible` whenever the element scrolls into view.
export function whenVisible(node, onVisible) {
	const observer = new IntersectionObserver((entries) => {
		if (entries.some((entry) => entry.isIntersecting)) onVisible();
	});
	observer.observe(node);
	return {
		update: (next) => (onVisible = next),
		destroy: () => observer.disconnect()
	};
}
