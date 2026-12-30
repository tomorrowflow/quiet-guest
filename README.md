[![whishper banner](misc/banner.png)](#whishper-reloaded--self-hosted-audio-transcription--subtitle-editor-100-local-whisper)

# Whishper Reloaded — Self-Hosted Audio Transcription & Subtitle Editor (100% Local, Whisper)

[![Docker Pulls](https://img.shields.io/docker/pulls/thespartan94/whishper-frontend?logo=docker)](https://hub.docker.com/r/thespartan94/whishper-frontend)
[![GitHub stars](https://img.shields.io/github/stars/DevDema/whishper-reloaded)](https://github.com/DevDema/whishper-reloaded/stargazers)
[![License](https://img.shields.io/github/license/DevDema/whishper-reloaded)](https://github.com/DevDema/whishper-reloaded/blob/main/LICENSE)
[![Last Commit](https://img.shields.io/github/last-commit/DevDema/whishper-reloaded)](https://github.com/DevDema/whishper-reloaded/commits/main)
[![Awesome Selfhosted](https://img.shields.io/badge/Awesome-Self--Hosted-007EC6?style=flat-square&logo=github)](https://github.com/awesome-selfhosted/awesome-selfhosted)

**Whishper Reloaded** is an open-source, **self-hosted audio transcription** suite with a full **web UI**.
Powered by **OpenAI Whisper** (Faster-Whisper), it runs **100% locally** — no cloud, no data leakage.
Transcribe, translate, and edit subtitles in SRT/VTT/TXT format from any audio or video file.

> **Project status:** This project began as [Whishper](https://github.com/pluja/whishper) by [Pluja](https://github.com/pluja), who remains the original creator and main contributor of the core idea and codebase. Whishper Reloaded is now maintained solo by me, [devdema](https://github.com/devdema), going forward. If you find this useful, please consider supporting the original project too.

## Table of Contents

- [Features](#features)
- [Quick Start](#quick-start)
- [Running with Docker](#running-with-docker)
- [Screenshots](#screenshots)
- [Comparison with Alternatives](#comparison-with-alternatives)
- [FAQ](#faq)
- [Contributing](#contributing)
- [Credits](#credits)

## Features

Everything from the original Whishper, plus a set of improvements added in this fork.

### Core features

- [x] 🗣️ **Transcribe any media** to text: audio, video, etc.
  - Transcribe from URLs (any source supported by yt-dlp).
  - Upload a file to transcribe.
- [x] 📥 **Download transcriptions in many formats**: TXT, JSON, VTT, SRT or copy the raw text to your clipboard.
- [x] 🌐 **Translate your transcriptions** to any language supported by [Libretranslate](https://libretranslate.com).
- [x] ✍️ **Powerful subtitle editor** so you don't need to leave the UI!
  - Transcription highlighting based on media position.
  - CPS (Characters per second) warnings.
  - Segment splitting.
  - Segment insertion.
  - Subtitle language selection.
- [x] 🏠 **100% Local**: transcription, translation and subtitle edition happen 100% on your machine (can even work offline!).
- [x] 🦜 **NVIDIA Parakeet**: choose a Parakeet model instead of Whisper, per transcription: `parakeet-tdt-0.6b-v3` (25 European languages), `parakeet-primeline` (German) or `parakeet-tdt-0.6b-v2` (English). They are downloaded on first use (about 2.5 GB each for the GPU) and take no prompt or hotwords.
- [x] 🚀 **Fast**: uses FasterWhisper as the Whisper backend: get much faster transcription times on CPU!
- [x] 👍 **Quick and easy setup**: use the quick start script, or run through a few steps!
- [x] 🔥 **GPU support**: use your NVIDIA GPU to get even faster transcription times!
- [x] 🐎 **CPU support**: no GPU? No problem! Whishper can run on CPU too.

### What's new in Whishper Reloaded

- [x] **Decoupled containers**: run backend, frontend and whishper-api as separate containers ([DockerHub frontend](https://hub.docker.com/r/thespartan94/whishper-frontend), [DockerHub backend](https://hub.docker.com/r/thespartan94/whishper-backend)). Useful if your powerful transcription machine is not always on and you need the service available at all times!
- [x] **Search across all transcriptions**, by file name and by what was said. A result opens the reading view at that passage.
- [x] **Better page loading** through pagination, avoiding blocking UI threads that made browsers lag.
- [x] **Feedback banners** on connections to available services, with a more fail-tolerant approach to translations and new transcriptions.
- [x] **Rename transcriptions** after a successful transcription.
- [x] **Import/Export via JSON**: download the current transcription as JSON, edit it externally for pre-processing, and reupload it for real-time editing.
- [x] **Real-time editing improvements**:
  - [x] Audio-only mode for the Whishper editor.
  - [x] Playback shortcuts [F7, F8, F9].
  - [x] Navigate through segments using TAB.
  - [x] Go to current segment / navigate to a specific segment number.

## Quick Start

Get a full **self-hosted Whisper transcription** stack running with **Docker Compose** in a few steps:

```bash
# 1. Clone the repository
git clone https://github.com/DevDema/whishper-reloaded.git
cd whishper-reloaded

# 2. Create your .backend.env and .frontend.env files (see "Environment files" below)

# 3. Bring the whole stack up
docker compose up -d
```

The web UI will then be available at `http://localhost:3000`.

## Project structure

Whishper is a collection of pieces that work together. The main pieces are:

- **Transcription-API**: the API that runs Faster-Whisper and NVIDIA Parakeet. Found in the `transcription-api` folder.
- **Whishper-Backend**: the backend that coordinates frontend calls, database, and tasks. Found in the `backend` folder.
- **Whishper-Frontend**: the frontend (web UI) of the application. Found in the `frontend` folder.
- **Translation (3rd party)**: the LibreTranslate container used for translating subtitles.
- **MongoDB (3rd party)**: the database that stores all information about your transcriptions.
- **Nginx (3rd party)**: the proxy that allows running everything from a single domain.

## Running with Docker

Thanks to the decoupled architecture, you can run all the components on a single machine, or split them across several machines (for example, keeping the GPU-heavy `whishper-api` on a separate, occasionally-on machine while the rest of the stack stays always available).

### Docker Compose

The following `docker-compose.yml` runs the backend, MongoDB and frontend on the same server, while `whishper-api` is hosted on a different machine:

```yaml
services:
  whishper-mongo:
    image: mongo:latest
    container_name: whishper-mongo
    env_file:
      - .backend.env
    restart: unless-stopped
    volumes:
      - ./db_data/db:/data/db
      - ./db_data/logs/:/var/log/mongodb/
    environment:
      MONGO_INITDB_ROOT_USERNAME: ${DB_USER:-whishper}
      MONGO_INITDB_ROOT_PASSWORD: ${DB_PASS:-whishper}
    expose:
      - 27017
    ports:
      - 27017:27017
    command: mongod --logpath var/log/mongodb/mongod.log

  whishper-frontend:
    image: thespartan94/whishper-frontend:latest
    container_name: whishper-frontend
    ports:
      - "3000:3000"
    expose:
      - 3000
    env_file:
      - .frontend.env
    volumes:
      - ./whishper-frontend/logs:/var/log/whishper
    depends_on:
      - whishper-backend

  whishper-backend:
    image: thespartan94/whishper-backend:latest
    container_name: whishper-backend
    ports:
      - 8080:8080
    env_file:
      - .backend.env
    volumes:
      - ./uploads:/uploads
      - ./whishper-backend/logs:/var/log/whishper
    depends_on:
      - whishper-mongo
```

### Environment files

The `docker-compose.yml` references two env files, one for the backend and one for the frontend.

`.backend.env`:

```env
UPLOAD_DIR=/uploads
ASR_ENDPOINT=<external-ip-address:8000> # assuming default port
DB_USER=whishper # if default
DB_PASS=whishper # if default
DB_ENDPOINT=whishper-mongo:27017
TRANSLATION_ENDPOINT=<external-ip-address:5000> # assuming default port
```

`.frontend.env`:

```env
PUBLIC_API_HOST=<external-public-api-host>
PUBLIC_TRANSLATION_API_HOST=<external-public-translation-api-host>
PUBLIC_INTERNAL_API_HOST=http://whishper-backend:8080
PUBLIC_WHISHPER_PROFILE=gpu # or cpu
```

### Summaries and action items

The reading view can summarize a conversation and list its decisions, open questions and action items, using a language model served by [Ollama](https://ollama.com). Add this to `.backend.env`:

```env
OLLAMA_ENDPOINT=<ollama-host:11434>
SUMMARY_MODEL=qwen3.8:27b # any model that runs on your hardware
```

The order matters: transcribe with speaker detection, name the speakers in the reading view, then create the summary. Tasks can only be assigned to the right people once everybody has a name. Every point links to the passage it comes from.

### Glossary

Speech recognition often misspells names and terms it does not know. List them on the **Glossary** page with their known misspellings, and every new transcription is corrected before it is saved. The reading view underlines each corrected term and shows what was transcribed instead.

- Only the listed misspellings are replaced, regardless of case, and whether their words are joined by a space, a hyphen or not at all. A word that also has its own meaning should not be listed.
- A term written with other capitals or an extra hyphen is corrected, too ("Cloud-IT" becomes "CloudIT"), unless it is all lower case.
- Changing the glossary does not change existing transcriptions.

**Corrections in the reading view** also extend the glossary. The button with the check mark opens a bar beside the text:

- Select words in the text and choose **Correct** to change them, in one place or in the whole transcript. "Remember for future transcripts" adds the misspelling to the glossary.
- Words that may be misheard names or terms are proposed: those that are capitalized and not common in the language of the transcription or in English. With a language model set up for summaries, opening the bar also asks it for the correct spellings and moves ordinary words out of the way. This works for German, English, Spanish, French, Italian and Portuguese.
- Each word can be listened to, and the last correction can be undone.

The glossary can be exported and imported as a CSV file with the columns `Term`, `Sounds like` and `Context`. Importing adds to the glossary and never deletes from it.

```csv
Term,Sounds like,Context
Nordwind AG,Nord Wint|Nordwint,Customer
```

### Known voices

With "Recognize voices" turned on under "Settings", people are recognized by their voice in new recordings, whether made in a meeting, in the room or uploaded. The "Name the speakers" dialog then suggests their names, and points out a name that does not fit the voice.

- A voice is learned when you save its name and the person speaks for at least 20 seconds in the recording. Correcting the name later also corrects what was learned.
- Nothing is named without you: every suggestion has to be saved.
- Recordings made before it was turned on have no voices to learn from.
- This needs speaker detection with pyannote.audio 4.
- Voice fingerprints are biometric data. It is off by default, everything stays on your server, and people should agree to it. A recording keeps the fingerprints of everybody in it, so that they can be named later. Deleting a voice in "Settings" also removes it from the recordings, and turning the feature off offers to delete all of them. Everybody who can open the app can see and delete the known voices.

The matching rules follow those of [meeting-transcriber](https://github.com/pasrom/meeting-transcriber).

### Recording online meetings

Whishper can send a bot to Teams, Zoom, Google Meet and Webex meetings. When the meeting is over, the recording is transcribed with speaker detection, and the "Name the speakers" dialog proposes names based on who the meeting platform saw speaking.

This uses [Attendee](https://github.com/attendee-labs/attendee), which runs next to Whishper:

```bash
./attendee-setup.sh # builds and starts Attendee, creates its API key
docker compose -f docker-compose.local.yml -f docker-compose.attendee.yml up -d
```

To use an existing Attendee server instead, set `ATTENDEE_URL` and `ATTENDEE_API_KEY` in `.backend.env`.

- The bot joins as a guest. Meetings that do not admit guests need a [signed-in bot](https://docs.attendee.dev/guides/signedinbots), and Zoom needs credentials. Both are set up in Attendee's own interface at `http://localhost:8002`.
- The bot shows the picture `backend/attendee/avatar.png`. To use your own, replace it with a PNG of 1280x640 pixels and rebuild the backend.
- The bot can announce the recording, spoken and in the chat, in German or English. Choose the language under "Settings".
- The bot is visible to everyone. Make sure that all participants agree to being recorded.
- Each running bot is a Chrome browser. Attendee suggests up to 4 CPU cores per bot.

#### Meetings from Outlook

Whishper can read your Outlook calendar and send the bot to every meeting with a category you choose, for example "Red category". It looks a week ahead, checks once a minute, and follows meetings that are moved or cancelled. It never changes the calendar.

1. Register an app in the [Entra admin center](https://entra.microsoft.com). Add the delegated Microsoft Graph permission `Calendars.Read`, and turn on "Allow public client flows" under Authentication. No client secret is needed, and several people can use the same app, each with their own Whishper.
2. Set `OUTLOOK_CLIENT_ID`, `OUTLOOK_TENANT_ID` and `CALENDAR_KEY` in `.backend.env`, see `example.backend.env`.
3. Restart the backend, open "Settings", connect Outlook and enter the category.

- In a recurring meeting, the category applies to every date. Use "Skip this one" in Whishper to leave out a single one. It stays skipped when it is moved, until you choose "Record after all".
- A marked meeting without a Teams, Zoom, Google Meet or Webex link is shown as a warning, because the bot cannot join it.
- The computer has to be awake. If it wakes up during a meeting, the bot joins late.
- If two people with their own Whishper mark the same meeting, two bots join.
- Whishper has no user accounts: everyone who can open it sees the titles of the scheduled meetings and can change these settings.

### Trying it on a Mac

Docker cannot use the graphics chip of a Mac. The [`mac-test`](mac-test/README.md) folder tests how well transcription, speaker detection and summaries run directly on Apple silicon.

The [`macos`](macos/README.md) folder contains a menu bar app that shows what is being recorded and records meetings in the room.

### Start the stack

Once your env files are in place, bring everything up with:

```bash
docker compose up -d
```

The web UI will be available at `http://localhost:3000`.

## Screenshots

| Dashboard | New transcription |
|:---:|:---:|
| ![Whishper Reloaded dashboard with transcription list, search, and status badges](docs/screenshots/home_page_light.png) | ![Upload or URL-based transcription with Whisper model, language, and VAD options](docs/screenshots/new_transcription_form.png) |
| **Subtitle editor** | **Download & export** |
| ![Video-synced subtitle editor with segment timing, CPS warnings, and translation controls](docs/screenshots/transcription_edit_page.png) | ![Export transcriptions as SRT, VTT, TXT, or JSON in multiple languages](docs/screenshots/download_form.png) |

<p align="center">
  <img src="docs/screenshots/home_page_translation_ongoing.png" alt="Transcription list showing in-progress translation status" width="720">
  <br><em>Translation jobs run in the background — status is visible directly from the dashboard.</em>
</p>

## Comparison with Alternatives

Looking for a **self-hosted Whisper alternative** or an **offline transcription** tool? Here is how Whishper Reloaded compares to popular options:

| Tool | Self-hosted | Web UI | Subtitle Editor | Translation | 100% Local |
|------|:-----------:|:------:|:---------------:|:-----------:|:----------:|
| **Whishper Reloaded** | ✅ | ✅ | ✅ | ✅ | ✅ |
| whisper.cpp | ✅ | ❌ | ❌ | ❌ | ✅ |
| MacWhisper | ❌ | ❌ | ✅ | ❌ | ✅ |
| Buzz | ❌ | ❌ | ❌ | ❌ | ✅ |
| Otter.ai | ❌ | ✅ | ❌ | ❌ | ❌ |
| Sonix | ❌ | ✅ | ✅ | ❌ | ❌ |

## FAQ

### Can I use Whishper Reloaded offline?

Yes. Whishper Reloaded runs **100% locally** — once you have the Docker images and Whisper model downloaded, no internet connection is required.

### How do I transcribe Italian audio?

Simply upload your Italian audio file and select "Italian" as the source language. Faster-Whisper supports 99+ languages including Italian, French, German, Spanish, Japanese, and more.

### Is there a Docker Compose setup?

Yes. See the [Quick Start](#quick-start) section for a one-line Docker Compose setup.

### Does it support GPU acceleration?

Yes. Whishper Reloaded supports NVIDIA GPU acceleration via CUDA for faster transcription. CPU-only mode is also supported.

### Can I translate transcriptions?

Yes. Using LibreTranslate, you can translate any transcription to any supported language.

### Which audio and video formats are supported?

Any format that FFmpeg can read, plus any URL supported by yt-dlp (YouTube, podcasts, and many more). Whishper extracts the audio and transcribes it automatically.

### Is Whishper Reloaded free?

Yes. It is fully open-source under the license shown in the badge above, and free to self-host on your own hardware.

## Contributing

Contributions are welcome! Feel free to open a PR with your changes, or take a look at the issues to see if there is something you can help with.

See [CONTRIBUTING.md](CONTRIBUTING.md) for local development setup and guidelines.

## Star History

<a href="https://www.star-history.com/#devdema/whishper&Date">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=devdema/whishper&type=Date&theme=dark" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=devdema/whishper&type=Date" />
   <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=devdema/whishper&type=Date" />
 </picture>
</a>

## Credits

- **[Whishper](https://github.com/pluja/whishper) by [Pluja](https://github.com/pluja)** — the original project and main contributor. Whishper Reloaded would not exist without it; please consider supporting the original idea.
- [Faster Whisper](https://github.com/guillaumekln/faster-whisper)
- [LibreTranslate](https://github.com/LibreTranslate/LibreTranslate)
- Maintained by [devdema](https://github.com/devdema).
