export type Transcription = {
    language: string;
    duration: number;
    segments: Segment[];
    id: string;
    translations: Translation[];
    diarize?: boolean;
    progress?: number;
    downloadingModel?: boolean;
    diarizing?: boolean;
    modelSize?: string;
    vad_filter?: boolean;
    vad_threshold?: number;
    vad_min_speech_duration_ms?: number;
    vad_min_silence_duration_ms?: number;
}

export type Segment = {
    start: number;
    end: number;
    text: string;
    score: number;
    uuid: string;
    words?: WordData[];
    speaker?: string;
    corrections?: Correction[];
};

// A place the glossary changed: `from` is what the speech recognition wrote.
export type Correction = {
    from: string;
    to: string;
    start: number;
};

export type GlossaryTerm = {
    id: string;
    term: string;
    soundsLike: string[];
    context: string;
};

type WordData = {
    start: number;
    end: number;
    text: string;
    score: number;
};

type Translation = {
    sourceLanguage: string;
    targetLanguage: string;
    text: string;
    segments: Segment[];
};
