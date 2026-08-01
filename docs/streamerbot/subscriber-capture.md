# streamer.bot — Subscriber Capture Configuration

Reproducible configuration for the **hybrid subscriber capture** path
(US-001 / Issue #1): streamer.bot pushes live subscription events to the Go
backend; the YouTube polling scheduler covers offline hours.

## 1. Trigger

| Setting | Value |
|---------|-------|
| Event type | **YouTube** → `New Subscriber` |
| Trigger name | `Deerngo — New Subscriber` |

> Path in streamer.bot: `Events` → `YouTube` → `New Subscriber`.
> Requires the YouTube account connection in streamer.bot using the
> `@Deer_NGO` channel.

## 2. Action

| Setting | Value |
|---------|-------|
| Action name | `Deerngo — Send Subscriber to Backend` |
| Sub-action type | **HTTP Request** (Core → HTTP) |
| Method | `POST` |
| URL | `http://192.168.1.121:8008/api/v1/subscribers` (LAN backend URL) |
| Content type | `application/json` |
| Timeout | 5 seconds |

### Request body (variables)

```json
{
  "youtube_handle": "%youtubeUserName%",
  "display_name": "%youtubeUserName%",
  "subscribed_at": "%youtubeUserSubscribedAt%",
  "source": "streamer_bot"
}
```

> Variable names depend on the streamer.bot version and YouTube event fields.
> Verify against the event preview in streamer.bot. `subscribed_at` must be an
> ISO 8601 timestamp; if the event provides a different format, add a C#/JS
> variable sub-action that formats it before the HTTP call.

## 3. AC-001e — Backend Down Behavior (mandatory)

When the backend is unreachable, the HTTP request sub-action fails. This is
**expected and safe**:

- ✅ **streamer.bot does not crash.** The HTTP action fails internally; the
  action chain stops, no other sub-actions run.
- ✅ **No chat error spam.** The action has **no** "Send Message to Channel"
  sub-action on failure — the failure is silent in chat.
- ✅ **Failure is logged.** In streamer.bot: `Logs` tab → the HTTP request
  error is recorded with timestamp and the failed URL.
- ✅ **Recovery is automatic.** The next YouTube polling cycle (every
  15 minutes) fetches the subscriber via the Data API and upserts it with
  `source=youtube_api`. The subscriber is not lost.

### Checklist to verify AC-001e

- [ ] Stop the Go backend (`docker compose stop` on the homelab).
- [ ] Trigger a test subscriber event in streamer.bot.
- [ ] Confirm streamer.bot logs the failed HTTP request and stays running.
- [ ] Confirm no message appears in chat.
- [ ] Start the backend; wait for the next poll cycle (or restart the server
      for an immediate poll).
- [ ] Confirm the subscriber exists in the database (`SELECT * FROM subscribers`).

## 4. Exporting the Configuration

To make the setup reproducible:

1. In streamer.bot: right-click the action → `Export Action…`
2. Save the JSON export into this repository: `docs/streamerbot/`
3. Import on a new machine via `Import Action…`

> The exported JSON contains no secrets (no API keys); it references the LAN
> backend URL only. The streamer.bot YouTube OAuth connection itself is
> machine-local and must be re-authorized per machine.

## 5. Endpoint Contract Reference

| Item | Value |
|------|-------|
| Endpoint | `POST /api/v1/subscribers` |
| Validation | `youtube_handle` (1–100), `display_name` (1–255), `subscribed_at` (ISO 8601), `source` must be `streamer_bot` |
| Success — new | `201 Created` + subscriber record |
| Success — existing | `200 OK` + `meta.upserted: true` (earliest `subscribed_at` preserved) |
| Validation failure | `400 VALIDATION_ERROR` with field details |
| Rate limit | 100 requests/minute per IP |
| Backend down | Connection refused → streamer.bot logs; poller recovers later |
