// Dates as the pages show them. `locale` is the language of the app.
const DAY = 24 * 60 * 60 * 1000;

function tag(locale) {
	const own = navigator.language ?? '';
	if (own.split('-')[0] === locale) return own; // with the habits of the country
	return !locale || locale === 'en' ? 'en-GB' : locale;
}

export const startOfDay = (date) => new Date(date.getFullYear(), date.getMonth(), date.getDate());

const daysFromToday = (date) => Math.round((startOfDay(date) - startOfDay(new Date())) / DAY);

const upper = (text) => text.charAt(0).toUpperCase() + text.slice(1);

export const formatTime = (date, locale) =>
	date.toLocaleTimeString(tag(locale), { hour: '2-digit', minute: '2-digit' });

export function formatLongDay(date, locale) {
	const parts = { weekday: 'long', day: 'numeric', month: 'long' };
	return upper(date.toLocaleDateString(tag(locale), parts));
}

// "Today", "Tomorrow", "Yesterday", or the date
export function formatDay(date, locale) {
	const days = daysFromToday(date);
	if (Math.abs(days) <= 1) {
		return upper(new Intl.RelativeTimeFormat(tag(locale), { numeric: 'auto' }).format(days, 'day'));
	}
	const parts = { weekday: 'short', day: 'numeric', month: 'long' };
	if (date.getFullYear() !== new Date().getFullYear()) parts.year = 'numeric';
	return upper(date.toLocaleDateString(tag(locale), parts));
}

export function formatLength(seconds) {
	const minutes = Math.round(seconds / 60);
	if (seconds < 60) return `${Math.round(seconds)} s`;
	return minutes < 60 ? `${minutes} min` : `${Math.floor(minutes / 60)} h ${minutes % 60} min`;
}

// A position in a recording: 4:05, or 1:04:05
export function formatPosition(seconds) {
	const whole = Math.floor(seconds || 0);
	const pad = (value) => String(value).padStart(2, '0');
	const minutes = Math.floor(whole / 60);
	if (minutes < 60) return `${minutes}:${pad(whole % 60)}`;
	return `${Math.floor(minutes / 60)}:${pad(minutes % 60)}:${pad(whole % 60)}`;
}
