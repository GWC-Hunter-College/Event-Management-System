# Notifications

What a bell in the site's header needs: the signed-in student's notifications, how many are unread, and marking them read. They're in-app only: nothing is sent by email or push ([decision 20](../README.md#decisions)).

Every route here is Proposed: none is in the planning PDF, and the legacy backend has nothing like them. They're the first phase of the design in `docs/proposals/notifications.md`, on the `docs/feature-proposals` branch.

**How they work:**

- **Each student has a row of their own** for everything they're told. The change that they hear about writes the rows, in its own transaction, through the [sender](internal.md#-notification-sender). No route creates one.
- **A row holds no text.** It points at what it's about, and the API writes the text when the list is read. So a title that's edited later is right in old notifications too.
- **One about something that's been deleted isn't in the list or the count.** If that's restored, its notifications come back, read or unread as they were.
- **Every route works only on the caller's own.** Someone else's notification gets the same `404` as one that doesn't exist.

Need: **Later** for every route. The frontend has no bell yet ([coverage.md](../coverage.md#every-page-app-shell)).

## The notification object

```json
{
  "id": 13,
  "type": "announcement.posted",
  "createdAt": "2026-10-15T03:30:00Z",
  "readAt": null,
  "club": { "id": 2, "name": "Girls Who Code @ Hunter", "thumbnailUrl": "<readable-logo-url>" },
  "text": "Girls Who Code @ Hunter posted: Welcome back!",
  "link": { "kind": "announcement", "id": 5 }
}
```

| Field | Notes |
| --- | --- |
| `id` | Newer notifications have higher ids. They can outgrow 32 bits, unlike the other ids. |
| `type` | What happened: one of the [types](#types) below. More will come. |
| `createdAt`, `readAt` | ISO 8601 in UTC with `Z`. `readAt` is `null` until the student has read it. |
| `club` | The club it's from. `thumbnailUrl` is its logo, and is left out if it has none. |
| `text` | What to show, as plain text. Always there, so a frontend can show a type that it doesn't know yet. |
| `link` | What to open when it's clicked. It isn't a URL, because each frontend has its own pages. |

### Types

| `type` | Who gets it | `text` | `link` |
| --- | --- | --- | --- |
| `announcement.posted` | The members of the clubs that an [announcement](announcements.md) is for, except whoever posted it | `{club} posted: {title}` | `{ "kind": "announcement", "id": <announcementId> }` |

**Nothing sends one yet**, because no announcement can be posted until its endpoints are built. The [seed](../../database/migrations/seed/2026_09_29_baseline_seed.sql) has some to try.

## 🔴 GET `/me/notifications`

Lists the caller's notifications, newest first.

**Auth:** 🔴 JWT. Scoped to the caller; no role is needed.

**Query params:**

| Name | Notes |
| --- | --- |
| `limit` | How many: 1 to 50, default 20. |
| `before` | A notification's id. Returns only older ones. For "load more", send the last id on the page. |
| `unread` | `true` returns only unread ones. `false`, or nothing, returns all. |

There's no `page`, as the event lists have. New notifications arrive at the top all the time, and would push some onto the next page a second time.

**Response `200`:**

```json
{
  "message": "Successfully fetched 1 notifications",
  "unreadCount": 1,
  "notifications": [{ "id": 13, "…": "a notification object" }]
}
```

`unreadCount` counts all of the caller's unread notifications, not only the ones on this page.

**Errors:**

| Status | Body | When |
| --- | --- | --- |
| `400` | `{"error": "Invalid limit. Must be between 1 and 50."}`, `{"error": "Invalid before. Must be a notification's id."}` or `{"error": "Invalid unread. Use true or false."}` | A bad parameter. |
| `401` | `{"error": "Missing or invalid token"}` | Not signed in. |
| `500` | `{"error": "Internal server error"}` | Database failure. |

**Status:** ⬜ Not in the deployed backend.

**In the new server:** built, `List` in [`internal/notifications/notifications.go`](../internal/notifications/notifications.go). The texts are in [`types.go`](../internal/notifications/types.go).

**Queries** (2): 1. [`notifications/list/SELECT_my_notifications.sql`](../../database/queries/notifications/list/SELECT_my_notifications.sql) (read) → 2. [`notifications/count/SELECT_my_unread_count.sql`](../../database/queries/notifications/count/SELECT_my_unread_count.sql) (read)

**Plan:** [query group 34](../../database/README.md#34-notifications)

## 🔴 GET `/me/notifications/unread-count`

Returns only the number for the badge. A page can ask for it when it loads, when its window gets the focus back, and every minute while it's visible.

**Auth:** 🔴 JWT. Scoped to the caller; no role is needed.

**Request:** no parameters or body.

**Response `200`:**

```json
{ "message": "Successfully counted unread notifications", "unreadCount": 2 }
```

**Errors:** `401` and `500`, as above.

**Status:** ⬜ Not in the deployed backend.

**In the new server:** built, `UnreadCount` in [`internal/notifications/notifications.go`](../internal/notifications/notifications.go).

**Queries** (1): 1. [`notifications/count/SELECT_my_unread_count.sql`](../../database/queries/notifications/count/SELECT_my_unread_count.sql) (read)

**Plan:** [query group 34](../../database/README.md#34-notifications)

## 🔴 PATCH `/me/notifications/{notificationId}`

Marks one notification read, or unread again. A page sends this when the student clicks one.

**Auth:** 🔴 JWT, and the notification is the caller's own.

**Path params:** `notificationId`, a required positive integer.

**Request body:** `{ "read": true }` or `{ "read": false }`.

**Response `200`:** the number that's left for the badge.

```json
{ "message": "Successfully updated notification 13", "unreadCount": 1 }
```

Marking one read that was read already changes nothing, and keeps the time it was first read.

**Errors:**

| Status | Body | When |
| --- | --- | --- |
| `400` | `{"error": "notificationId must be a positive integer"}`, `{"error": "The body must be a JSON object"}`, or `{"error": "Validation failed", "errors": [{"field": "read", "message": "is required"}]}` | A bad id or body. |
| `401` | `{"error": "Missing or invalid token"}` | Not signed in. |
| `404` | `{"error": "Notification with id 13 not found"}` | There's no such notification, or it's someone else's. |
| `500` | `{"error": "Internal server error"}` | Database failure. |

**Status:** ⬜ Not in the deployed backend.

**In the new server:** built, `Mark` in [`internal/notifications/notifications.go`](../internal/notifications/notifications.go).

**Queries** (3; steps 1–2 in one transaction): 1. [`notifications/get/EXISTS_my_notification.sql`](../../database/queries/notifications/get/EXISTS_my_notification.sql) (read, `404`) → 2. [`notifications/update/UPDATE_notification_read.sql`](../../database/queries/notifications/update/UPDATE_notification_read.sql) (write) → 3. [`notifications/count/SELECT_my_unread_count.sql`](../../database/queries/notifications/count/SELECT_my_unread_count.sql) (read, the response)

**Plan:** [query group 34](../../database/README.md#34-notifications)

## 🔴 POST `/me/notifications/read-all`

Marks the caller's notifications read: "Mark all as read".

**Auth:** 🔴 JWT. Scoped to the caller; no role is needed.

**Request body:** `{ "upTo": 13 }`, the highest id that the page shows, so that one that arrived since stays unread. Without `upTo`, or with no body at all, it marks everything.

**Response `200`:**

```json
{ "message": "Marked 3 notifications read", "unreadCount": 0 }
```

It also marks notifications about something that's been deleted, which the list and the badge leave out. So the message can have a higher number than the badge had, and those come back read if what they're about is restored.

**Errors:**

| Status | Body | When |
| --- | --- | --- |
| `400` | `{"error": "The body must be a JSON object"}`, or `{"error": "Validation failed", "errors": [{"field": "upTo", "message": "must be a positive integer"}]}` | A bad body. |
| `401` | `{"error": "Missing or invalid token"}` | Not signed in. |
| `500` | `{"error": "Internal server error"}` | Database failure. |

**Status:** ⬜ Not in the deployed backend.

**In the new server:** built, `MarkAll` in [`internal/notifications/notifications.go`](../internal/notifications/notifications.go).

**Queries** (2; step 1 in a transaction, so that it's tried again after a deadlock): 1. [`notifications/update/UPDATE_my_notifications_read.sql`](../../database/queries/notifications/update/UPDATE_my_notifications_read.sql) (write) → 2. [`notifications/count/SELECT_my_unread_count.sql`](../../database/queries/notifications/count/SELECT_my_unread_count.sql) (read, the response)

**Plan:** [query group 34](../../database/README.md#34-notifications)
