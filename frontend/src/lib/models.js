// The speech models offered in the forms. Keep in step with transcription-api/models.py
// and, for the Parakeet languages, transcription-api/backends/parakeet.py.
const WHISPER_LANGUAGES = [
	'ar', 'be', 'bg', 'bn', 'ca', 'cs', 'cy', 'da', 'de', 'el', 'en', 'es', 'fr', 'it', 'ja', 'nl',
	'pl', 'pt', 'ru', 'sk', 'sl', 'sv', 'tk', 'tr', 'zh'
];

const PARAKEET_LANGUAGES = {
	'parakeet-tdt-0.6b-v3': [
		'bg', 'cs', 'da', 'de', 'el', 'en', 'es', 'et', 'fi', 'fr', 'hr', 'hu', 'it', 'lt', 'lv',
		'mt', 'nl', 'pl', 'pt', 'ro', 'ru', 'sk', 'sl', 'sv', 'uk'
	],
	'parakeet-primeline': ['de'],
	'parakeet-tdt-0.6b-v2': ['en']
};

export const DEFAULT_MODEL = 'large-v3';

export const MODEL_GROUPS = [
	{
		name: 'Whisper',
		models: [
			'tiny', 'tiny.en', 'base', 'base.en', 'small', 'small.en', 'medium', 'medium.en',
			'large-v2', 'large-v3', 'large-v3-turbo'
		]
	},
	{ name: 'Parakeet', models: Object.keys(PARAKEET_LANGUAGES) }
];

export const isParakeet = (model) => model in PARAKEET_LANGUAGES;

export const languagesFor = (model) => ['auto', ...(PARAKEET_LANGUAGES[model] ?? WHISPER_LANGUAGES)];

// Models for a single language say so in the list.
export function modelLabel(model) {
	const languages = PARAKEET_LANGUAGES[model];
	return languages?.length === 1 ? `${model} (${languages[0]})` : model;
}
