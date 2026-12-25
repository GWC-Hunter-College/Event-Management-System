# API module layout

How the code of the `api/` module is arranged, where each endpoint's code is or will go, and the shared pieces the endpoints depend on. The module is one Go HTTP server that replaces the Lambda handlers in [`infrastructure/legacy/`](../infrastructure/legacy/), which are still what's deployed. How to run it is in [README.md](README.md#running-the-server). Endpoint behavior is documented there too, the planning PDF is compared with the code in [pdf-coverage.md](pdf-coverage.md), and the schema and query groups are in [database/README.md](../database/README.md).

## Boundary

```text
Frontend -> API -> Database
```

The API is the layer through which separately maintained frontends reach backend data. AWS Lambda, API Gateway, Cognito, S3, and RDS are the current adapters and hosting choices. The server is a plain `net/http` handler, and Cognito and S3 sit behind small Go interfaces, so the endpoints don't depend on any of them and the tests don't need them.

**Reusable**, the last column in the tables below, describes application behavior that can carry over from the legacy handler, not whether a Lambda can be copied unchanged. AWS coupling usually means extracting an adapter; it doesn't make the behavior unusable.

## Directory layout

```text
api/
├── cmd/server/          main: reads the settings, connects, serves, and stops cleanly
└── internal/
    ├── config/          the settings, from environment variables
    ├── server/          the list of routes, and what every request goes through
    ├── web/             JSON: request bodies, responses and errors
    ├── auth/            who is calling: Cognito tokens, and the caller's students row
    ├── storage/         links to show and upload image files: the Files interface, and
    │                    S3 behind it
    ├── audit/           the edit history: who changed a club or an event, and what
    ├── clubs/           the club endpoints
    ├── events/          the event endpoints, and the event object they share
    ├── images/          uploading club logos and event flyers
    ├── me/              the endpoints about the signed-in student
    ├── memberships/     joining and leaving a club
    ├── notifications/   the student's notifications: the list, the badge, marking read, and
    │                    sending them
    └── apitest/         what the tests share: the whole server on a seeded database,
                         with stand-ins for Cognito and S3
```

Endpoints get one package per resource, matching the pages in [`endpoints/`](endpoints/), and one file per endpoint. There used to be a tree of route-shaped folders here, such as `clubs/{clubId}/members/join/`. Go can't import a path with `{` in it, and a package per endpoint would only hold one function.

To follow a request, start at [`internal/server/routes.go`](internal/server/routes.go), which lists every route with the function that serves it. The matching query tree is in the [database reference](../database/README.md#directory-layout).

## Endpoint locations

The Code column links to an endpoint's file once it's built. Until then it names the package it will go in, which may not exist yet. The SQL for every query group except 17 is already at its path in `database/queries/` (31 of 34 groups written, 2 partial; see the [database summary](../database/README.md#query-group-summary)). The Queries column gives directories; the exact files each endpoint runs, in order, are on its **Queries** line in [endpoints/](endpoints/).

### Internal

| Function | Code | Queries | Reusable |
| --- | --- | --- | --- |
| [🔵 Cognito student sync](endpoints/internal.md#-cognito-student-sync-trigger) | The trigger itself stays outside this module. The first signed-in request does the same job, in [`internal/auth/auth.go`](internal/auth/auth.go). | `database/queries/students/ensure/` | Yes, after extracting Cognito event parsing and the AWS credential/connection adapter. |
| [🔵 Image metadata write (PDF `POST /images`)](endpoints/internal.md#-image-metadata-write-pdf-post-images) | [`internal/images/images.go`](internal/images/images.go), shared by each confirm. | The shared image insert, inside the route-appropriate confirm transaction. | Built. |
| [🔵 Notification sender](endpoints/internal.md#-notification-sender) | [`internal/notifications/send.go`](internal/notifications/send.go), for every change that people are told about. | `database/queries/notifications/create/`, inside the transaction that makes the change. | Built. |

### Me

| Endpoint | Code | Queries | Reusable |
| --- | --- | --- | --- |
| [`GET /me`](endpoints/me.md#-get-me) | [`internal/me/me.go`](internal/me/me.go) | `database/queries/me/get/` | Built. |
| [`GET /me/clubs`](endpoints/me.md#-get-meclubs) | [`internal/me/me.go`](internal/me/me.go) | `database/queries/me/clubs/list/` | Built. |
| [`GET /me/events`](endpoints/me.md#-get-meevents) | [`internal/me/me.go`](internal/me/me.go) | `database/queries/me/events/list/` | Built. |
| PDF path `GET /me/clubs/events` | Served by `GET /me/events`; the PDF path is added as an alias only if a client needs it. | `database/queries/me/events/list/` | Partial; `GET /me/events` is reusable, and the PDF path itself isn't built. |
| [`GET /me/clubs/eboard`](endpoints/me.md#-get-meclubseboard) | `internal/me/` | `database/queries/me/clubs/list/`, with the rows filtered by role in the API. There's no e-board query of its own ([query group 17](../database/README.md#17-my-e-board-clubs)). | Partial. |

### Clubs and memberships

| Endpoint | Code | Queries | Reusable |
| --- | --- | --- | --- |
| [`GET /clubs`](endpoints/clubs.md#-get-clubs) | [`internal/clubs/list.go`](internal/clubs/list.go) | `database/queries/clubs/list/` | Built. |
| [`POST /clubs`](endpoints/clubs.md#-post-clubs) | [`internal/clubs/create.go`](internal/clubs/create.go) | `database/queries/clubs/create/` | Built. |
| [`GET /clubs/{clubId}`](endpoints/clubs.md#-get-clubsclubid) | [`internal/clubs/get.go`](internal/clubs/get.go) | `database/queries/clubs/get/` | Built. |
| [`PATCH /clubs/{clubId}`](endpoints/clubs.md#-patch-clubsclubid) | `internal/clubs/` | `database/queries/clubs/update/` and `database/queries/clubs/tags/replace/` ([query group 30](../database/README.md#30-club-update)). | N/A until built. |
| [`POST /clubs/{clubId}/members/me`](endpoints/memberships.md#-post-clubsclubidmembersme) | [`internal/memberships/memberships.go`](internal/memberships/memberships.go) | `database/queries/clubs/members/create/` | Built. |
| [`DELETE /clubs/{clubId}/members/me`](endpoints/memberships.md#-delete-clubsclubidmembersme) | [`internal/memberships/memberships.go`](internal/memberships/memberships.go) | `database/queries/clubs/members/leave/` | Built. |
| [`GET /clubs/{clubId}/members`](endpoints/memberships.md#-get-clubsclubidmembers) | `internal/memberships/` | `database/queries/clubs/members/list/` | N/A until built. |
| [`GET /clubs/{clubId}/eboard`](endpoints/memberships.md#-get-clubsclubideboard) | `internal/memberships/` | Prefer the shared `database/queries/clubs/members/list/`. | N/A until built. |
| [`PUT /clubs/{clubId}/members/roles`](endpoints/memberships.md#-put-clubsclubidmembersroles) | `internal/memberships/` | `database/queries/clubs/members/update_role/` | N/A until built. |
| [`POST /clubs/{clubId}/verification`](endpoints/verification.md#-post-clubsclubidverification) | `internal/verification/` | `database/queries/clubs/verification/create/` | N/A until built. |
| [`DELETE /clubs/{clubId}/verification`](endpoints/verification.md#-delete-clubsclubidverification) | `internal/verification/` | `database/queries/clubs/verification/delete/` | N/A until built. |

### Events

| Endpoint | Code | Queries | Reusable |
| --- | --- | --- | --- |
| [`GET /clubs/{clubId}/events`](endpoints/club-events.md#-get-clubsclubidevents) | [`internal/events/list.go`](internal/events/list.go) | `database/queries/clubs/events/list/` | Built. |
| [`POST /clubs/{clubId}/events`](endpoints/club-events.md#-post-clubsclubidevents) | [`internal/events/create.go`](internal/events/create.go) | `database/queries/events/create/` | Built. |
| [`GET /clubs/{clubId}/events/drafts`](endpoints/club-events.md#-get-clubsclubideventsdrafts) | [`internal/events/list.go`](internal/events/list.go) | `database/queries/clubs/events/drafts/`, which fixes the status to `draft` ([query group 21](../database/README.md#21-club-draft-events)). | Built. |
| [`GET /events`](endpoints/events.md#-get-events) | [`internal/events/list.go`](internal/events/list.go) | `database/queries/events/read/` with a list wrapper. | Built. |
| [`GET /events/{eventId}`](endpoints/events.md#-get-eventseventid) | [`internal/events/get.go`](internal/events/get.go) | `database/queries/events/read/` with a single-event wrapper. | Built. |
| PDF paths `GET /events/{eventId}/description` and `/clubs` | No separate endpoint; served by `GET /events/{eventId}`. | `database/queries/events/read/` | Partial as separate routes; the combined behavior is reusable. |
| [`GET /events/{eventId}/images`](endpoints/events.md#-get-eventseventidimages) | `internal/images/` | `database/queries/events/read/` (visibility) and `database/queries/events/images/list/` | Partial; needs a storage-provider abstraction. The query and the posted-visibility check exist. |
| [`GET /auth/events/{eventId}`](endpoints/event-management.md#-get-autheventseventid) | [`internal/events/get.go`](internal/events/get.go) | `database/queries/events/read/` and `database/queries/authorization/events/can_manage/`. | Built. |
| [`GET /auth/events/{eventId}/images`](endpoints/event-management.md#-get-autheventseventidimages) | `internal/images/` | `database/queries/events/images/list/` plus the shared authorization query. | Partial; needs the policy and a storage adapter. The SQL exists. |
| [`PATCH /auth/events/{eventId}`](endpoints/event-management.md#-patch-autheventseventid) | [`internal/events/update.go`](internal/events/update.go) | `database/queries/events/update/` | Built. |
| [`POST /auth/events/{eventId}/thumbnails`](endpoints/event-management.md#-post-autheventseventidthumbnails) | [`internal/images/flyer.go`](internal/images/flyer.go) | N/A for signing; the confirm step uses `database/queries/events/thumbnails/confirm/`. | Built. |
| [`POST /auth/events/{eventId}/images`](endpoints/event-management.md#-post-autheventseventidimages) | `internal/images/` | `database/queries/events/images/confirm/` for the confirm step. | Partial; the signer and confirm behavior are reusable after adding the policy, storage adapter, and transaction. |
| [`DELETE /auth/events/{eventId}`](endpoints/event-management.md#-delete-autheventseventid) | `internal/events/` | `database/queries/events/delete/` | N/A until built. |
| [`POST /auth/events/{eventId}/restore`](endpoints/event-management.md#-post-autheventseventidrestore) | `internal/events/` | `database/queries/events/restore/` and `database/queries/authorization/events/manages_owner_club/`. | N/A until built. |

### Images

| Endpoint | Code | Queries | Reusable |
| --- | --- | --- | --- |
| [`POST /clubs/{clubId}/thumbnails`](endpoints/images.md#-post-clubsclubidthumbnails) | [`internal/images/logo.go`](internal/images/logo.go) | N/A for presigning; the confirm step uses `database/queries/clubs/thumbnails/confirm/`. | Built. |
| [`POST /clubs/{clubId}/thumbnails/confirm`](endpoints/images.md#-post-clubsclubidthumbnailsconfirm) | [`internal/images/logo.go`](internal/images/logo.go) | `database/queries/clubs/thumbnails/confirm/` | Built. |
| [`POST /clubs/{clubId}/events/{eventId}/thumbnails`](endpoints/images.md#-post-clubsclubideventseventidthumbnails) | Replaced by `POST /auth/events/{eventId}/thumbnails`: only one signer should exist. | N/A | Built, at the other path. |
| [`POST /clubs/{clubId}/events/{eventId}/thumbnails/confirm`](endpoints/images.md#-post-clubsclubideventseventidthumbnailsconfirm) | [`internal/images/flyer.go`](internal/images/flyer.go) | `database/queries/events/thumbnails/confirm/` | Built. |
| [`POST /clubs/{clubId}/events/{eventId}/images`](endpoints/images.md#-post-clubsclubideventseventidimages) | `internal/images/` | N/A for presigning. | Yes, after introducing a storage-provider abstraction and an authorization policy. |
| [`POST /clubs/{clubId}/events/{eventId}/images/confirm`](endpoints/images.md#-post-clubsclubideventseventidimagesconfirm) | `internal/images/` | `database/queries/events/images/confirm/` | Yes, after extracting the database and storage adapters and making the confirm step one transaction. |
| [`GET /clubs/{clubId}/events/{eventId}/images`](endpoints/images.md#-get-clubsclubideventseventidimages) | `internal/images/` | The shared `database/queries/events/images/list/`. | Partial; the response and signing behavior are reusable after adding a visibility policy and a storage-provider abstraction. The module has the SQL the legacy handler is missing. |
| [`DELETE /images/{imageId}`](endpoints/images.md#-delete-imagesimageid) | `internal/images/` | `database/queries/images/get/` and `database/queries/images/delete/`. The S3 object is deleted later, by the purge's storage adapter. | N/A until built. |

### Admins

| Endpoint | Code | Queries | Reusable |
| --- | --- | --- | --- |
| [`GET /admins`](endpoints/admins.md#-get-admins) | `internal/admins/` | `database/queries/admins/list/` and `database/queries/authorization/admins/is_admin/`. | N/A until built. |
| [`GET /admins/{studentId}`](endpoints/admins.md#-get-adminsstudentid) | `internal/admins/` | `database/queries/admins/get/` | Partial; the schema intent is clear, but the stub isn't parameterized, working SQL. |
| [`POST /admins`](endpoints/admins.md#-post-admins) | `internal/admins/` | `database/queries/admins/create/` | N/A until built. |
| [`DELETE /admins/{studentId}`](endpoints/admins.md#-delete-adminsstudentid) | `internal/admins/` | `database/queries/admins/delete/` | Partial; only obsolete SQL-shaped notes exist. |
| [`POST /admins/purge`](endpoints/admins.md#-post-adminspurge) | `internal/admins/` | `database/queries/events/purge/`, `database/queries/images/purge/`, and `database/queries/announcements/purge/`, plus the storage adapter for S3 deletes. | N/A until built. |
| [`GET /clubs/{clubId}/announcements`](endpoints/announcements.md#-get-clubsclubidannouncements) | `internal/announcements/` | `database/queries/clubs/announcements/list/` | N/A until built. |
| [`GET /announcements/{announcementId}`](endpoints/announcements.md#-get-announcementsannouncementid) | `internal/announcements/` | `database/queries/announcements/read/` | N/A until built. |
| [`GET /clubs/{clubId}/announcements/drafts`](endpoints/announcements.md#-get-clubsclubidannouncementsdrafts) | `internal/announcements/` | `database/queries/clubs/announcements/drafts/` | N/A until built. |
| [`GET /auth/announcements/{announcementId}`](endpoints/announcements.md#-get-authannouncementsannouncementid) | `internal/announcements/` | `database/queries/announcements/read/` and `database/queries/authorization/announcements/can_manage/` | N/A until built. |
| [`POST /clubs/{clubId}/announcements`](endpoints/announcements.md#-post-clubsclubidannouncements) | `internal/announcements/` | `database/queries/announcements/create/` | N/A until built. |
| [`PATCH /auth/announcements/{announcementId}`](endpoints/announcements.md#-patch-authannouncementsannouncementid) | `internal/announcements/` | `database/queries/announcements/update/` | N/A until built. |
| [`DELETE /auth/announcements/{announcementId}`](endpoints/announcements.md#-delete-authannouncementsannouncementid) | `internal/announcements/` | `database/queries/announcements/delete/` | N/A until built. |
| [`POST /auth/announcements/{announcementId}/restore`](endpoints/announcements.md#-post-authannouncementsannouncementidrestore) | `internal/announcements/` | `database/queries/announcements/restore/` and `database/queries/authorization/announcements/manages_owner_club/` | N/A until built. |

### Notifications

| Endpoint | Code | Queries | Reusable |
| --- | --- | --- | --- |
| [`GET /me/notifications`](endpoints/notifications.md#-get-menotifications) | [`internal/notifications/notifications.go`](internal/notifications/notifications.go) | `database/queries/notifications/list/` and `count/` | Built. |
| [`GET /me/notifications/unread-count`](endpoints/notifications.md#-get-menotificationsunread-count) | [`internal/notifications/notifications.go`](internal/notifications/notifications.go) | `database/queries/notifications/count/` | Built. |
| [`PATCH /me/notifications/{notificationId}`](endpoints/notifications.md#-patch-menotificationsnotificationid) | [`internal/notifications/notifications.go`](internal/notifications/notifications.go) | `database/queries/notifications/get/`, `update/` and `count/` | Built. |
| [`POST /me/notifications/read-all`](endpoints/notifications.md#-post-menotificationsread-all) | [`internal/notifications/notifications.go`](internal/notifications/notifications.go) | `database/queries/notifications/update/` and `count/` | Built. |

### Operational

| Endpoint | Code | Queries | Reusable |
| --- | --- | --- | --- |
| [`GET /health`](endpoints/operational.md#-get-health) | [`internal/server/routes.go`](internal/server/routes.go) | N/A | Yes, after extracting the Lambda/API Gateway adapter. |
| [`GET /database/test`](endpoints/operational.md#-get-databasetest) | Not a public route in the design; equivalent coverage belongs in protected diagnostics or integration tests. | N/A | Partial as a connectivity test; it isn't part of the public API contract. |

### Behaviors without contract tests

These legacy behaviors have no contract tests. Each needs one before its `api/` version replaces the legacy handler, so that the behavior is kept or changed on purpose:

- The public event lists' strict date bounds, joined-row pagination, unordered map grouping, partial club associations, and fixed placeholder thumbnails ([event object](endpoints/events.md#event-object)).
- `GET /events/{eventId}` requires only a non-empty ID, matches it with `LIKE`, and caps joined rows at 100.
- The current event-image handlers trust client-provided metadata and don't verify the S3 object before inserting into the database.
- The club-scoped image handlers ignore `{clubId}`; that behavior isn't carried into the `/auth/events` routes.
- Hard-coded stub responses (for example, the `GET /events/{eventId}/images` stub) aren't contracts.

## Shared authentication and authorization dependencies

Current behavior of each helper is in [endpoints/internal.md](endpoints/internal.md).

| Capability | Current source | Current use | Module home |
| --- | --- | --- | --- |
| Extract verified `sub` and optional email | [`extract_sub.go`](../infrastructure/legacy/utils/auth/extract_sub.go) | Club and event creation, and the membership handlers | Built: the token check in [`internal/auth/cognito.go`](internal/auth/cognito.go), behind the `Verifier` interface |
| Ensure a student row exists | [`ensure_student.go`](../infrastructure/legacy/utils/auth/ensure_student.go) | All six JWT-attached handlers | Built: `Gate.SignedIn` in [`internal/auth/auth.go`](internal/auth/auth.go) |
| Check club e-board/owner role | [`club_authorization.go`](../infrastructure/legacy/utils/auth/club_authorization.go) and a duplicate [`lambda/internal` helper](../infrastructure/legacy/lambda/internal/auth/club_authorization/club_authorization.go) | **No deployed handler calls it** | Built: `RequireManager` in [`internal/clubs/clubs.go`](internal/clubs/clubs.go), using [query group 13](../database/README.md#13-club-authorization) |
| Check event-associated club role | [`event_authorization.go`](../infrastructure/legacy/utils/auth/event_authorization.go) and a duplicate [`lambda/internal` helper](../infrastructure/legacy/lambda/internal/auth/event_authorization/event_authorization.go) | **No deployed handler calls it** | Built: `RequireManager` in [`internal/events/events.go`](internal/events/events.go), using [query group 14](../database/README.md#14-event-authorization) |
| Format validation errors | [`validation_error.go`](../infrastructure/legacy/utils/errors/validation_error.go) | Club and event create handlers | Built: `web.Invalid` in [`internal/web/error.go`](internal/web/error.go) |

A Cognito JWT establishes identity only. It doesn't establish admin, membership, e-board, owner, or event authority. No deployed handler calls a role check, so each endpoint lists its missing role check as a known issue.

## Build order

The pieces depend on each other in this order. Each step needs the ones before it.

1. **Built.** The server, JSON responses, sign-in, and the caller's students row.
2. **Built.** The public reads.
3. **Built.** The `/me` reads, and joining and leaving a club.
4. **Built.** The role checks, then creating and updating events.
5. **Built.** Creating clubs, and uploading logos and flyers.
6. **Built.** Sending notifications, reading them, and marking them read.
7. The other planned (⬜) routes, each when a screen needs it.
8. Switching the frontends from the Lambda handlers to this server. `infrastructure/legacy/` stays the working reference until that switch is reviewed.

The product and design decisions still open are listed under [Open questions](README.md#open-questions).

## Files

- [`api/README.md`](README.md): the endpoint index.
- [`api/endpoints/`](endpoints/): the per-resource endpoint reference.
- `api/LAYOUT.md`: this module layout.
- [`api/pdf-coverage.md`](pdf-coverage.md): the planning PDF compared with the code.
- [`api/coverage.md`](coverage.md): the frontend's screens mapped to endpoints.
- `api/cmd/` and `api/internal/`: the server's code, described under [Directory layout](#directory-layout).
- `api/go.mod` and `go.sum`: the Go module. It uses the [database module](../database/README.md) from this repository through a `replace`.
- [`infrastructure/legacy/lambda/api/`](../infrastructure/legacy/lambda/api/): the current handler source.
- [`infrastructure/legacy/gateway/`](../infrastructure/legacy/gateway/): the current API Gateway route and integration source.
- [`infrastructure/legacy/utils/auth/`](../infrastructure/legacy/utils/auth/): the current authentication and authorization helpers.
- [`database/README.md`](../database/README.md): schema and query groups.
