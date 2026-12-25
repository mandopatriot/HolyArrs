---
title: Alerts
description: Send Discord, email, Telegram, ntfy, Gotify, Pushover or webhook messages when a request waits, a download finishes, a title lands in the Library or a health check breaks.
level: Setup
sidebar: { order: 5 }
---

An Alert sends a message when something happens: a request waits, a download finishes, a movie lands, a health check breaks. It goes to Discord, email, Telegram, ntfy, Gotify, Pushover or your own webhook. You need the **Change settings** permission.

## Add an Alert

1. Open **Settings > Where to Send** and select **Add an Alert**.
2. Give it a **Name** and pick a **Kind**: Discord, email, Telegram, ntfy, Gotify, Pushover or **Webhook (JSON)**.
3. Fill in the kind's fields (see [Kinds](#kinds)).
4. Under **When to send**, untick the moments you do not want. All start ticked except **Daily summary**, **Cover art changed** and, for email, **Emails from plugins**; **All of these** and **None of these** work on a whole group.
5. Leave **Send messages** on and select **Save**.
6. Select **Send a test** on the card. You should see the message arrive and the card show **Last sent**.

## Kinds

### Discord

In Discord, open the channel settings, then **Integrations > Webhooks**, and copy the link. Paste it into **Discord link**; it starts with `https://discord.com/`. People who added their Discord user ID to their account are mentioned in messages about their requests.

### Email

| Field | What to enter |
| --- | --- |
| **Mail server**, **Port** | Your mail server |
| **Security** | STARTTLS (port 587), TLS (port 465) or None. None only for a mail server on your own network |
| **From address** | The sender address |
| **Mail user name**, **Mail password** | The mail account |
| **Staff addresses** | One or more, split by commas |

Messages about a request go to the people who asked, at their account address. Everything else goes to the staff addresses.

**Emails from plugins** lets a plugin you allowed, such as one that sends a newsletter, send its own emails through this Alert's mail server. It is off until you tick it. The staff addresses don't get them. If you tick it on more than one Alert, the first one sends.

Who gets those emails is up to you, the owner. Open **Settings > Notifications > Email** and look for **Who gets emails from plugins**. It is there while an email Alert that is on has the tick:

- Everybody with an account is listed with their email from **My account**. Everybody starts off. Turn on the people who should get them.
- Somebody without an email shows **No email yet**. You can turn them on once they have added one in **My account**, or you have in **Settings > People**.
- Add other addresses for people without an account, then turn them on.

Each person gets their own email and doesn't see the others. Every plugin with that permission writes to the same people, at most 50. Somebody you turned on can turn it off, and on again, in **My account**; the list then says that they left. Once you turn somebody off, they can't come back by themselves. If you restore a backup, look at the list: it doesn't know who left after the backup was made. A newsletter may show titles that an age limit hides, and the list marks those people.

A plugin can put an **Unsubscribe** link in its emails when you give it the address HolyArrs opens at. The link needs no sign-in: it opens a page with one button, and pressing it turns that reader off. You hear about it in **History** and through every Alert with **Plugin messages** ticked. Good to know:

- The link works only where HolyArrs can be reached. Behind a VPN it does nothing for readers outside, who can reply to the email instead.
- Gmail and Yahoo show their own unsubscribe button only with an `https` address that their servers can reach. If you have a sign-in page in front of HolyArrs, let `/api/v1/plugin-emails/leave/` through.
- Tailscale Funnel lets only the AI connection through, so the link doesn't work with a Funnel address.
- A link turns off one line of the list. Somebody whose email is on two lines, such as an account and an added address, still gets the emails through the other one.
- Whoever gets a forwarded email can press the button too. The list shows who left, and you can turn them on again.

### Telegram, ntfy, Gotify and Pushover

| Kind | Fields |
| --- | --- |
| Telegram | **Bot token** from @BotFather, **Chat ID** (user, group or channel ID, or `@channel`), optional **Topic ID** (in a group with Topics: the last number in the topic's link; empty posts to General). Message the bot or add it to the group first |
| ntfy | **Server address** (empty means ntfy.sh), **Topic**, optional **Access token**. Anyone who knows the topic can read it, including who asked for a title; pick a hard-to-guess name or use your own server |
| Gotify | **Server address**, **App token** |
| Pushover | **User key** (group keys work), **App token** |

These four get the same short message as Discord: a title line and the details below it.

Telegram sends it with the title's poster, or the album cover or artist photo for music. Request messages also say who asked and give a short description. Buttons under the message open the title on TMDB and IMDb, or on MusicBrainz for music. A message with no picture, with text too long for a photo caption, or whose photo Telegram refuses, arrives as text.

ntfy sends the same picture as an attachment, with the same buttons, and request messages say who asked and give a short description. The ntfy app downloads the picture from where it is hosted, so your ntfy server does not need attachments turned on. A message with no picture, or that ntfy refuses with one, arrives as text. A phone that cannot reach the picture shows the text without it.

### Webhook

Paste your receiver's address into **Webhook link**. Each message is one JSON `POST`; see [What a webhook receives](#for-experts). An optional **Secret** either signs each message or is sent as a bearer token (**What the secret does**). Use it to run your own steps when a download finishes or files land in the Library, for example copying a finished show to another folder.

## Choices

### When to send

| Moment | Goes to | When |
| --- | --- | --- |
| **New request** | Staff | A movie, show or artist waits for approval |
| **Approved** | Requesters | Their request was approved |
| **Declined** | Requesters | Declined, with your note |
| **Ready** | Requesters | Files are in the Library |
| **New episodes** | Requesters and followers | At most 1 per show per hour. Each person can turn these off |
| **New albums** | Artist followers | At most 1 per artist per hour |
| **Problem reported** | Staff | Someone reported a title. Reports are at `/requests/reports` |
| **Problem fixed** | Reporter | With your reply |
| **Sent to download** | Staff | A release went to a downloader |
| **Downloaded** | Staff | The downloader finished a download. The import comes next |
| **Download failed** | Staff | A download failed and its release was turned down |
| **In the Library** | Staff | Files were placed, including a better copy |
| **Renamed** | Staff | Files got new names |
| **Added** | Staff | A title was added by hand, from a list or from a request |
| **Deleted** | Staff | A movie, show, season or episodes left the Library |
| **Health** | Staff | A [health check](../run/health.md) broke or is fixed |
| **Needs a decision** | Staff | A download or import needs you |
| **Daily summary** | Staff | Each morning, what came in and what failed |
| **Cover art changed** | Staff | A title got new cover art |
| **Plugin messages** | Staff | A plugin sends a message |
| **Emails from plugins** | The people you turned on, one email each | Email only. A plugin sends an email it wrote itself |

### Season packs

Below the list, **Season packs** decides what one download with many episodes sends: **One Alert for the pack**, with a line per episode, or **One Alert per episode**.

### Reach the local network

Off by default. While off, Discord Alerts go only to discord.com and other kinds only to internet servers; links to this machine or your home network are refused, even after a name lookup. Turn it on for a mail server or receiver at home. Redirects are never followed.

### Pause an Alert

Untick **Send messages**. The card shows **Off** and the Alert stays.

### Passwords and tokens

Stored encrypted, then shown as **Stored**. Leave the field empty to keep it. Point an Alert at another server and you type the secret again; a stored secret never goes to a new place.

## If it does not work

**Symptom:**
> Paste the Discord link

**Cause:** the link does not start with `https://discord.com/`.
**Fix:** copy the webhook link again. For a Discord-like server at home, turn on **Reach the local network**.

**Symptom:**
> Points to the local network, which this Alert may not reach

**Cause:** the server is on this machine or your home network.
**Fix:** turn on **Reach the local network**.

**Symptom:** **Last try failed** with an answer of 401 or 404.
**Cause:** the link or token is wrong. These are not retried.
**Fix:** correct it and select **Send a test**.

**Symptom:** the person who asked got nothing.
**Cause:** no email address or Discord user ID on their account, the moment is unticked, or they turned off new episodes.
**Fix:** check those three.

## For experts

<details class="ha-more"><summary>Retries</summary>

A timeout, a slow-down answer or a server error is retried after 5 s, 30 s and 2 min. A longer wait asked by the server is honoured, up to 5 min. A refusal, such as a wrong link, is not retried. Each failure adds an "Alert could not be sent" row to History.

</details>

<details class="ha-more"><summary>What a webhook receives</summary>

One `POST` per message, `Content-Type: application/json`, with these headers:

| Header | Value |
| --- | --- |
| `X-HolyArrs-Event` | The moment, such as `downloaded`, `import`, `download_failed` or `test` |
| `X-HolyArrs-Delivery` | Random ID for this message |
| `X-HolyArrs-Timestamp` | With **Signs each message**: seconds since 1970 |
| `X-HolyArrs-Signature` | With **Signs each message**: `sha256=` plus hex HMAC-SHA256 of `<timestamp>.<delivery>.<body>`, keyed with your secret |
| `Authorization` | With **Is sent as a bearer token**: `Bearer <secret>` |

With **Nothing**, no secret is sent. When signing, refuse old timestamps and delivery IDs you have seen, so a copied message cannot be replayed.

A finished download:

```json
{
  "moment": "downloaded",
  "event_kind": "download_finished",
  "subject": "Downloaded: Arrival (2016)",
  "text": "Download 3f2a9c1b: finished\nrelease: Arrival.2016.1080p.WEB\ndownloader: qBittorrent\nsave_path: Arrival.2016.1080p.WEB",
  "at": "2025-01-01T17:58:40Z",
  "movie": { "id": 12, "name": "Arrival", "year": 2016, "tmdb": "329865", "imdb": "tt2543164" },
  "data": { "state": "finished", "progress": 1, "release": "Arrival.2016.1080p.WEB", "release_id": 7, "downloader": "qBittorrent", "save_path": "Arrival.2016.1080p.WEB" }
}
```

The import that follows:

```json
{
  "moment": "import",
  "event_kind": "import_done",
  "subject": "In the Library: Arrival (2016)",
  "text": "Import done: 1 placed by hardlink\nfrom: Arrival.2016.1080p.WEB",
  "at": "2025-01-01T18:04:11Z",
  "movie": { "id": 12, "name": "Arrival", "year": 2016, "tmdb": "329865", "imdb": "tt2543164" },
  "data": { "from": "Arrival.2016.1080p.WEB", "paths": [{ "from": "Arrival.2016.1080p.WEB.mkv", "to": "Arrival (2016).mkv", "method": "hardlink" }] }
}
```

| Moment | `event_kind` |
| --- | --- |
| `grab` | `download_sent` |
| `downloaded` | `download_finished` |
| `download_failed` | `download_failed` |
| `import` | `import_done` or `import_partly_done` |

Other fields appear when they apply: `test`, `show` and `episodes`, `artist` and `tracks`, `report`, `people`. `people` holds requester names, never addresses. `data` holds the reasons and paths from the History row behind the message. A full path on this machine (a download folder, a Library folder) is cut to its last name. Any `2xx` answer counts as delivered.

</details>

## Related

- [Health checks](../run/health.md)
- [Approving requests](../requests/approving.md)
- [Users and roles](roles.md)
