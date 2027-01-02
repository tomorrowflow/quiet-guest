# Installing the server

One script installs Quiet Guest on Linux and on a Mac. It checks the computer, asks a few questions, then builds and starts everything in Docker.

```bash
curl -fsSL https://raw.githubusercontent.com/tomorrowflow/quiet-guest/main/install/install.sh | bash
```

If you already have the code, start `install/install.sh` in it instead.

## What you need

| | Linux with an NVIDIA card | Mac |
|---|---|---|
| Docker | [Docker Engine](https://docs.docker.com/engine/install/) and the [NVIDIA Container Toolkit](https://docs.nvidia.com/datacenter/cloud-native/container-toolkit/latest/install-guide.html) | [Docker Desktop](https://www.docker.com/products/docker-desktop/) |
| Memory for Docker | 8 GB, better 16 GB | 8 GB, better 16 GB, [see below](#memory-for-docker-on-a-mac) |
| Free disk space | about 40 GB, more for large language models | about 40 GB |
| Transcribes with | Whisper `large-v3` on the graphics card | Parakeet on the processor |
| Summaries | Ollama is installed with it | [Ollama](https://ollama.com/download), which you install yourself |

Linux without an NVIDIA card works like the Mac, but without summaries, unless you name another computer with Ollama: `OLLAMA_ENDPOINT=<host>:11434 SUMMARIES=yes`.

### Memory for Docker on a Mac

Docker Desktop may only use a part of the memory of your Mac, half of it unless you change that. Recognizing speech and telling speakers apart needs the most: about 7 GB for a meeting of 20 minutes, and more for longer ones. With too little, a transcription can stop with an error.

| Memory of your Mac | Memory limit for Docker |
|---|---|
| 16 GB | 8 GB, for short recordings. Better without summaries on the same Mac |
| 24 GB | 12 GB |
| 32 GB or more | 16 GB |

To see how much memory your Mac has, open the Apple menu and choose **About This Mac**. Then set the limit:

1. Open **Docker Desktop** and click the gear at the top right.
2. Choose **Resources** on the left.
3. Move **Memory limit** to the value from the table.
4. Click **Apply** and wait until Docker is running again.

Do not give Docker everything: macOS needs the rest, and so does Ollama, which writes the summaries outside of Docker.

Docker on Linux uses the memory of the computer as it needs it. Nothing has to be set there.

## The questions

- **Should other computers be able to open it?** Without that, only programs on the same computer can. There are no user accounts, so whoever can open Quiet Guest sees all recordings. The connection is not encrypted; put a proxy with a certificate in front of it if you need that.
- **The Hugging Face token** is needed to tell speakers apart. The script says where to get it, and checks it.
- **Online meetings** installs [Attendee](https://github.com/attendee-labs/attendee), which joins them.
- **Summaries and tasks** suggests a language model that fits the memory.

## Afterwards

The script leaves a shortcut in the folder `quiet-guest` in your home folder:

```bash
~/quiet-guest/quiet-guest            # update, or answer the questions again
~/quiet-guest/quiet-guest status
~/quiet-guest/quiet-guest stop       # and start
~/quiet-guest/quiet-guest logs api   # also: backend, app, web, attendee-worker, ...
~/quiet-guest/quiet-guest uninstall  # keeps the recordings, unless you confirm deleting them
```

It does not update or stop while a meeting is being recorded.

`~/quiet-guest/.env` holds the settings and keys. **Keep a copy**: without the keys, the database cannot be opened. More can be set there, followed by `quiet-guest start`: `DEFAULT_MODEL`, `LT_LOAD_ONLY` (languages for translations), `SUMMARY_LANGUAGE`, `OUTLOOK_CLIENT_ID` and `OUTLOOK_TENANT_ID`.

## Without questions

```bash
QUIET_GUEST_YES=1 HF_TOKEN=<token> NETWORK=yes MEETINGS=yes SUMMARIES=no PORT=3000 ./install.sh
```

## Other setups

An installation made with `docker-compose.local.yml` or another file is not taken over. Its recordings stay where they are, and the script asks for another port while it runs.
