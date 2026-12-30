---
title: Request log
description: See every voice request, what Encore matched and which Kodi calls it made.
---

The **Request log** page lists every request Alexa sends to Encore, newest first, and updates live as new ones arrive. It is the first place to look when a command doesn't do what you expected.

Each entry shows the time, the Echo, the locale, the intent, what Alexa heard, the Kodi instance it went to, how long it took, and the outcome:

| Outcome | Meaning |
| --- | --- |
| played | Something started playing. |
| ok | A command that doesn't play anything (volume, navigation, …) succeeded. |
| asked | Encore asked which title you meant, or asked a follow-up. |
| not_found | Nothing in the library matched well enough. |
| unlinked | The Echo isn't linked to a Kodi instance and there is no default. |
| error | Something went wrong, such as Kodi being unreachable. |

Filter by Echo, by outcome or by text.

The **Library** page groups the requests that went wrong by phrase, with counts, so a title Alexa keeps mishearing can be given an alias in one step; see [phrases that didn't match](/encore/guides/matching/#phrases-that-didnt-match). **Fix in Library** on a request that went wrong opens that list for its Kodi instance.

## Request details

Opening an entry shows:

- the **slots** Alexa filled (title, room, numbers, …). Alexa has one Room slot for both rooms and devices, so it reads **Device** when it named a device, as in `Command = "stop", Device = "TV"`; the log keeps it as Room, and Replay sends it that way.
- under **Target Kodi**, the room or device the request named: a device and its room ("TV device in Lounge"), another name for a room, or the room itself. A room named at the end of a search ("play Bluey in the lounge") shows here too, though it never fills the Room slot. A room without its own Kodi instance plays on the Echo's, so the target can differ from the room shown. See [rooms](/encore/guides/echo-devices/#rooms).
- the **match**: the normalised query, the decision and its margin, and the candidates with their score breakdown (see [matching](/encore/guides/matching/)).
- a **note** when Encore chose how to carry out the request, such as why a [search](/encore/guides/search/) showed the library, or why Alexa ended a session. Alexa never sends Encore an answer it couldn't match to any command: it asks the question again, then ends the session, so the log shows the question followed by `session ended: EXCEEDED_MAX_REPROMPTS`.
- the **Kodi calls** Encore made, in order, with each one's duration and result.
- the **timing**: how long verifying Alexa's signature, matching and talking to Kodi took, and the total Alexa waited for an answer. Verifying needs Amazon's signing certificate, which Encore downloads once and keeps in memory; on start it fetches the one the last request used, so the first request after a restart doesn't wait for it.
- the **speech** Alexa was given to say.

**Replay** runs the request again against the current library index without touching Kodi, and shows the words Encore searched for, the Kodi instance and room it would use, what it would say and which Kodi calls it would make. Use it after adding an [alias](/encore/guides/matching/#aliases) to check the fix. To try a phrase nobody has said yet, use [Try a phrase](/encore/guides/deploy-skill/#try-a-phrase) on the Alexa skill page.

A new Echo's Alexa device ID (`amzn1.ask.device.…`) is shown here too, for when you [declare devices in config](/encore/guides/echo-devices/#declare-rooms-and-devices-in-config).

## Usage stats

**Usage stats**, opened from the button on the Request log page, counts what the request log holds over the last 24 hours, 3 days or 7 days:

- the number of requests, the success rate, the failures and the busiest hour of the day;
- **Requests over time**, by the hour for the last 24 hours and by the day for longer ranges, with each bar's failures at its foot;
- **By hour of day**, every day in the range added up hour by hour, to show when the household talks to Encore;
- the **outcomes**, named as in the log;
- the ten **most requested titles** and **most used intents**. A request that played something counts under the title it played; any other counts under what Alexa heard. When Encore asks which one you meant, only your answer counts. Spellings that differ only in case count as one;
- the requests from each **Echo device** and each **room**. Echos Encore no longer knows count together, as do Echos in no room.

Days and hours are counted in the timezone set under **Settings → General**, or the server's when none is set. Requests from Amazon's simulator during a [deploy](/encore/guides/deploy-skill/) are left out. The stats count again as new requests arrive.

Because the log keeps at most 500 requests, a busy household's oldest days may be cut short. Each chart has a table behind it that screen readers read out. The same counts come from `GET /api/v1/requests/stats` in the [API](/encore/reference/api/endpoints/).

## Retention

Encore keeps the most recent 500 requests and nothing older than seven days, whichever limit is reached first. The log lives in Encore's database, so it is included in [backups](/encore/guides/storage/#backups).

## Nothing arrives?

If no entry appears when you speak to the skill, either Alexa isn't reaching Encore or Encore refused the request. Requests that fail Encore's timestamp, signature or skill ID checks are refused before they are logged; the overview counts them under **Needs attention** with the check that refused them (a stale timestamp means the host's clock is off), and Encore's own log names each one (`ENCORE_LOG_LEVEL=debug` for more detail). If the overview counts nothing, Alexa isn't reaching Encore: check the public address on the Alexa skill page and your [reverse proxy](/encore/guides/reverse-proxy/#check-it), including [bot protection and country blocks](/encore/guides/reverse-proxy/#bot-protection-waf-and-country-blocks).
