# 🔔 Notifications

The notification bell in the dashboard tells an account about scans that finished while nobody was watching them, and about sites whose risk went up.

A notification is created when an account scan ends and:

- it was started by a [schedule](./Schedules.md), whether it ended `COMPLETED` or `FAILED`; or
- it ended `COMPLETED` with a higher [risk score](./Dashboard.md#-risk-score) than the account's previous completed scan of the same `target_url`.

Free scans have no owner, so they leave none. There is one notification per scan: the end message delivered twice, a dead-lettered task for a scan that already finished, or a [stuck scan](./Scans.md#-stuck-scans) being closed all reach the same row. Notifications are written after the results are committed, so a failure to write one never loses results; it is logged.

## 📡 Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/users/notifications` | The 20 newest notifications of the account, newest first, and the number of unread ones. |
| `POST` | `/api/users/notifications/read` | Marks notifications as read: the listed ones, or all of them when the body has no `ids`. Answers with the new unread count. |

```json
{
  "notifications": [
    {
      "id": "01a3…",
      "scan_id": "01a1…",
      "schedule_id": "01a2…",
      "target_url": "https://shop.example.com",
      "scan_status": "COMPLETED",
      "risk": 39,
      "previous_risk": 25,
      "created_at": "2026-11-30T07:00:12Z",
      "read_at": null,
      "favicon": "3f2a…"
    }
  ],
  "unread": 1
}
```

- `schedule_id` is null for a scan the user started; such a scan is only here because its risk went up.
- `risk` is null when the scan failed or has no test outcome; `previous_risk` is null when the site had no earlier completed scan on this account.
- `favicon` is the site icon's hash, as on scan lists; see [Site icons](./Scans.md#-site-icons).

`POST /api/users/notifications/read` takes `{"ids": ["…", "…"]}` with at most 100 IDs, or `{}`. IDs that belong to another account change nothing. A malformed ID answers `400 VALIDATION_FAILED` with `fields.ids = "invalid"`, more than 100 with `fields.ids = "max"`. The route requires the same `Origin` check as other writes. Deleting the account deletes its notifications.
