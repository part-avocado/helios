# ConnectionKit

ConnectionKit lets outside review platforms read the hours people [submit](dashboard.md#submit), never their logged time.

## Set up a platform

1. Sign in and open [ConnectionKit](../site/connectionkit.html).
2. Choose **New platform**, name it, and pick the scopes to request.
3. Wait for a neoadmin to grant them. The platform shows **Active** once they do.
4. Choose **New key** and pick its scopes. Copy both values; the key is shown once:

```
CK_CLIENT_ID=ck_...
CK_CLIENT_KEY=cks_...
```

Keep both on your server: browsers can't call the API.

## Scopes

| Scope | Allows |
| --- | --- |
| `submissions:link` | `GET /submissions/{id}`: one submission, from the link the person hands in. |
| `submissions:person` | `GET /submissions?slack=`: anyone's submissions, by Slack ID. |
| `submissions:records` | `GET /submissions/{id}/records`: the records a submission counted. |
| `projects:keys` | Adds each project's key, such as `github.com/you/site`, to answers. |
| `bans:read` | Adds `ban` to answers: `reason` and `at`, or `null`. |

A key can use only the scopes granted to its platform. Taking a scope from the platform takes it from every key at once.

## Call the API

Send the client ID and key with HTTP Basic auth:

```
curl -u "$CK_CLIENT_ID:$CK_CLIENT_KEY" "https://your-site/api/connectionkit/v1/submissions/rzNPxYE1modL8ngG"
```

| Call | Returns |
| --- | --- |
| `GET /api/connectionkit/v1/me` | `client_id`, `platform`, `key` (`name`, `hint`, `expires_at`), and `scopes`. No scope needed. |
| `GET /api/connectionkit/v1/submissions/{id}` | `person` (`slack_id`, `name`, `created_at`, `deleted_at`), `submission`, and `earlier`: the same project's earlier submissions. |
| `GET /api/connectionkit/v1/submissions?slack=` | `person` and `submissions`, newest first. |
| `GET /api/connectionkit/v1/submissions/{id}/records` | The records, one JSON object per line, whose SHA-256 is `records_sha256`. |

Submissions have the fields the [Submissions API](run-server.md#submissions-api) lists.

Errors:

| Status | Meaning |
| --- | --- |
| 401 | Wrong client ID or key, or the key was revoked or expired. |
| 403 | The key lacks the scope, or the platform is archived. |
| 404 | No such submission or call. |

## Manage keys and platforms

- **Rotate** makes a new key with the same name and scopes. The old key keeps working for 24 hours.
- **Revoke** stops a key at once.
- **Archive** stops every key until you unarchive the platform.
- **Delete** removes the platform, its client ID, and every key for good.
- **Deleting an account or banning someone** deletes every platform they own, with its keys and collaborators, and removes them from platforms they collaborate on. Lifting a ban restores none of it.

## Owners and collaborators

| | Owner | Collaborator |
| --- | --- | --- |
| Make, rotate, and revoke keys | Yes | Yes |
| Change name, website, and requested access | Yes | No |
| Add and remove collaborators | Yes | Leave only |
| Archive and delete | Yes | No |

Limits:

- A platform has up to 10 collaborators and 20 keys.
- You can own up to 50 platforms, archived ones included, and collaborate on up to 150.

## Grant access

Neoadmins and superadmins grant scopes under Platforms in the [review app](run-server.md#review-app). Waiting requests come first. **Save access** grants exactly the scopes checked.
