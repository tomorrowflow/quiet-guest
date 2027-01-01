# Notice

Quiet Guest is free software under the GNU Affero General Public License, version 3. The full text
is in [LICENSE](LICENSE). It comes without any warranty.

Source code: <https://github.com/tomorrowflow/quiet-guest>

## Based on Whishper and Whishper Reloaded

Quiet Guest is a modified version of these projects, both under the same license:

- **Whishper**, copyright (C) 2023 pluja: <https://github.com/pluja/whishper>
- **Whishper Reloaded** by DevDema, which continues Whishper: <https://github.com/DevDema/whishper-reloaded>

The copyright of their code stays with its authors. The git history of this repository contains
their original commits, with names and dates.

Quiet Guest has been changed from Whishper Reloaded since October 2026. Among the additions are
speaker detection and names, known voices, online meetings, the Outlook calendar, summaries and
tasks, the dictionary, the installer and the Mac app. The git history lists every change.

Some names inside the program still say `whishper`, for example the Go module, the database and
the containers.

## Used together with Attendee

Online meetings are joined by **Attendee**, copyright (c) 2025 Attendee Labs, LLC:
<https://github.com/attendee-labs/attendee>

- Attendee is not part of this repository and not covered by its license. It is under the
  [Elastic License 2.0](https://github.com/attendee-labs/attendee/blob/main/LICENSE).
- It runs as a separate program, and Quiet Guest talks to it over its web interface (API).
- The installer builds it from a **modified** copy, <https://github.com/tomorrowflow/attendee>. The
  changes are a sharper picture of the guest and, on the branch `arm64`, an image for ARM.
- The Elastic License does not allow offering Attendee to others as a hosted or managed service.
- Attendee is optional. Without it, everything except joining online meetings works.

## Word lists

The word lists in `backend/glossary/words` have their own license, see the
[README](backend/glossary/words/README.md) there.
