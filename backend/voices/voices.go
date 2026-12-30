// Package voices recognizes people by their voice. The rules follow those of
// https://github.com/pasrom/meeting-transcriber, the limits were checked with
// recordings made in a room.
package voices

import (
	"math"
	"slices"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/models"
)

const (
	maxDistance  = 0.40 // cosine distance up to which two voices can be the same
	minLead      = 0.10 // over the second most similar person
	minMatchTime = 5.0  // seconds of speech, the fingerprint of less says little
	minLearnTime = 20.0 // seconds of speech
	maxSamples   = 5    // per person, the newest are kept
)

// distance is 0 for the same direction, and about 1 for unrelated voices. It is
// infinite if the embeddings cannot be compared.
func distance(a, b []float64) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return math.Inf(1)
	}
	var dot, aa, bb float64
	for i := range a {
		dot += a[i] * b[i]
		aa += a[i] * a[i]
		bb += b[i] * b[i]
	}
	d := 1 - dot/math.Sqrt(aa*bb)
	if math.IsNaN(d) {
		return math.Inf(1)
	}
	return d
}

// Match finds the known person each voice of a recording sounds like. `alike` has every
// clear match. In `names`, each person appears only once, with the most similar voice.
// What was learned from the recording itself does not count.
func Match(t *models.Transcription, known []models.KnownVoice) (names, alike map[string]string) {
	names, alike = map[string]string{}, map[string]string{}
	type claim struct {
		label    string
		distance float64
	}
	claims := map[string]claim{}
	for label, voice := range t.Voices {
		if voice.Seconds < minMatchTime {
			continue
		}
		name, best, second := "", math.Inf(1), math.Inf(1)
		for _, person := range known {
			d := math.Inf(1)
			for _, sample := range person.Samples {
				if sample.TranscriptionID != t.ID {
					d = min(d, distance(voice.Embedding, sample.Embedding))
				}
			}
			if d < best {
				name, best, second = person.Name, d, best
			} else {
				second = min(second, d)
			}
		}
		if best > maxDistance || second-best < minLead {
			continue
		}
		alike[label] = name
		if c, taken := claims[name]; !taken || best < c.distance || best == c.distance && label < c.label {
			claims[name] = claim{label, best}
		}
	}
	for name, c := range claims {
		names[c.label] = name
	}
	return names, alike
}

// Learn updates the known voices with the names the user gave in a recording. It
// replaces what was learned from this recording before, so correcting a name also
// corrects the known voices. It returns those to save, and the IDs of those to delete.
func Learn(t *models.Transcription, known []models.KnownVoice) (save []models.KnownVoice, remove []primitive.ObjectID) {
	people := slices.Clone(known)
	touched := make([]bool, len(people))
	for i := range people {
		kept := []models.VoiceSample{}
		for _, sample := range people[i].Samples {
			if sample.TranscriptionID != t.ID {
				kept = append(kept, sample)
			}
		}
		touched[i] = len(kept) != len(people[i].Samples)
		people[i].Samples = kept
	}

	labels := []string{}
	for label := range t.Voices {
		labels = append(labels, label)
	}
	slices.Sort(labels)
	for _, label := range labels {
		name, voice := strings.TrimSpace(t.SpeakerNames[label]), t.Voices[label]
		if name == "" || voice.Seconds < minLearnTime || len(voice.Embedding) == 0 {
			continue
		}
		i := slices.IndexFunc(people, func(p models.KnownVoice) bool { return strings.EqualFold(p.Name, name) })
		if i < 0 {
			i = len(people)
			people = append(people, models.KnownVoice{ID: primitive.NewObjectID()})
			touched = append(touched, false)
		}
		touched[i] = true
		people[i].Name = name
		people[i].UpdatedAt = time.Now().UTC()
		people[i].Samples = append(people[i].Samples, models.VoiceSample{TranscriptionID: t.ID, Voice: voice})
		if extra := len(people[i].Samples) - maxSamples; extra > 0 {
			people[i].Samples = people[i].Samples[extra:]
		}
	}

	for i, person := range people {
		if touched[i] && len(person.Samples) == 0 {
			remove = append(remove, person.ID)
		} else if touched[i] {
			save = append(save, person)
		}
	}
	return save, remove
}

// Join returns the voices after the speakers `from` were joined into `into`. The
// fingerprint of the joined speaker is the mean, weighted by how much each one speaks.
func Join(all map[string]models.Voice, from []string, into string) map[string]models.Voice {
	joined := map[string]models.Voice{}
	for label, voice := range all {
		if !slices.Contains(from, label) {
			joined[label] = voice
		}
	}
	for _, label := range from {
		voice, found := all[label]
		if !found {
			continue
		}
		target, found := joined[into]
		if !found {
			joined[into] = voice
			continue
		}
		if len(target.Embedding) != len(voice.Embedding) {
			continue
		}
		a, b := weight(target), weight(voice)
		sum := make([]float64, len(target.Embedding))
		for i := range sum {
			sum[i] = a*target.Embedding[i] + b*voice.Embedding[i]
		}
		joined[into] = models.Voice{Embedding: sum, Seconds: target.Seconds + voice.Seconds}
	}
	return joined
}

// weight makes the length of an embedding equal to the seconds it was made from.
func weight(v models.Voice) float64 {
	var squares float64
	for _, x := range v.Embedding {
		squares += x * x
	}
	if squares == 0 {
		return 0
	}
	return v.Seconds / math.Sqrt(squares)
}
