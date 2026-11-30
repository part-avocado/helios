# Running a server

The site is one Cloudflare Worker. It uses:

- a D1 database, for summaries;
- an R2 bucket, for every report and per-prompt record;
- a Durable Object per account, which takes records as they arrive and pushes them to open dashboards.

<a id="cloudflare"></a>
## Deploy to Cloudflare

The Worker is in the `worker` folder of the [repository](https://github.com/part-avocado/helios) and serves the pages in `site`. Needs a Cloudflare account and Node.js 22 or later.

### Run locally

```
cd worker
npm install
cp .dev.vars.example .dev.vars
npm run dev
```

`.dev.vars` signs every visitor in as the Slack user ID in `DEV_LOGIN`, on localhost only. Open the address printed and follow the dashboard's setup steps.

### Put it online

Connect the repository to Cloudflare. Nothing to install or sign in to on your computer.

1. In the Cloudflare dashboard, open Workers & Pages, Create, Import a repository. Choose your fork of the [repository](https://github.com/part-avocado/helios).
2. Name the Worker `helios`. Set root directory `worker`, build command `npm ci`, deploy command `npm run deploy`. Save and deploy. The first deploy creates the D1 database, its tables, and the R2 bucket. It runs without the secrets, and the site says it is not set up yet.
3. Create a Hack Club Auth app as in [Sign-in](#hca-app): scopes `openid`, `profile`, and `slack_id`; redirect URI `https://<worker>.<your-subdomain>.workers.dev/auth/callback`. Cloudflare shows the address under the Worker's Settings, Domains & Routes.
4. Under the Worker's Settings, Variables and Secrets, add secrets: `SESSION_SECRET` (any long random text), `HCA_CLIENT_ID`, `HCA_CLIENT_SECRET`, and `ADMINS`. Later deploys, such as a push to the branch, keep them.

If the deploy fails:

- **Bucket:** turn on R2 for your Cloudflare account, once, under R2 in the dashboard.
- **D1 or R2 permissions:** open the Worker's Settings, Builds, and give its API token D1 Edit and Workers R2 Storage Edit access.

### Deploy from your computer

In `worker`, run `npx wrangler login`, then `npm run deploy`. Add secrets in the dashboard or with `npx wrangler secret put <NAME>`.

> [!IMPORTANT]
> Deploy with `npm run deploy`, not `npx wrangler deploy` alone. It applies the D1 migrations before the new code goes live. Deploying by hand? Run `npx wrangler d1 migrations apply DB --remote` first.

The code reads columns that migrations add. Example: migration `0026_capped_days.sql` adds `prompt_days.uncapped_seconds`, which every flush of a day's records writes. Code deployed before that migration fails each flush until it is applied, and records wait meanwhile.

### Settings

| Setting | Meaning |
| --- | --- |
| `SESSION_SECRET` | Signs sign-in cookies. Changing it signs everyone out. |
| `HCA_CLIENT_ID`, `HCA_CLIENT_SECRET` | Your Hack Club Auth app. |
| `ADMINS` | Slack user IDs of the superadmins, comma-separated. They add every other reviewer in [the review app](#review-app). |
| `GITHUB_TOKEN` | Optional secret. Lets the hourly check ask GitHub which claimed commits exist, their dates, and their accounts. Without it, commits are linked but not checked, and the review app says so. |
| `MIN_VERSION` | Optional variable, such as `v0.6.0`. Older helios versions, and ones too old to report a version, are told to run `helios update` and can't sync until they do. Empty accepts every version. Raise it only for a fix that needs it: those versions' records wait on their computers and arrive too late to be credited. |
| `UPLOAD_BURST` | Uploads one account may send at once: 1,000, refilled one a second. |
| `RECENT_RECORDS_PER_DAY` | Records dated in the last two days, per account per day: 30,000. |
| `OLD_RECORDS_PER_DAY` | Older records per account per day: 100,000, enough for a first sync of a year. Raise it to import more. |
| `REPORT_BYTES_PER_DAY` | Optional variable. Bytes of signed reports per account per day: 256 MB when empty. Past it, the site answers 429. Only each account's newest 20 reports that failed their signature check are kept in full. |

The three upload limits:

- Past a limit, the site answers 429 with `Retry-After`, and helios keeps the records to send later.
- The defaults are about ten times the heaviest honest use.
- Records held back over 5 minutes arrive late and aren't credited. Lower the limits with care.

Other notes:

- Change a secret later in the dashboard.
- For your own domain, add a [custom domain](https://developers.cloudflare.com/workers/configuration/routing/custom-domains/) to the Worker and use it in the redirect URI.
- Cloudflare accepts uploads up to 100 MB.

<a id="review-app"></a>
## The review app

Reviewing has its own app at `/review/`, with its own API under `/api/review/`. Reviewers get a Review link in the top bar.

### Levels

| Level | Who | Access |
| --- | --- | --- |
| Superadmin | The Slack IDs in `ADMINS`. | Everything below. Add or remove neoadmins. |
| Neoadmin | Added by a superadmin. | Read every account: computers, projects, and a log of every report sent. Each log entry shows what the report held, which days and projects changed, and links to the report as it arrived. Add and remove reviewers. Ban people. |
| Reviewer | Added by a neoadmin or superadmin. | Look a person up by Slack ID. Read their total per project, each project's graphs, and their time through the [Stats API](#stats-api). Nothing else. |

### Add or ban someone

Look up their Slack ID. Their account view has Access and Bans panels.

- **Add:** choose a level in the Access panel.
- **Before first sign-in:** a Slack ID that has never signed in opens a view with only those two panels, so it can be added or banned.
- **Limit:** no one can add, remove, or ban someone at their own level or above. A neoadmin can't touch another neoadmin.

The Reviewers and Bans pages list every level holder and every ban, with links to each account view.

### Project activity

Each person's page has a Project activity panel. For one project at a time, it draws:

- engaged time and lines added and removed per day;
- the times of the week they work;
- each work block's length against its engaged share.

The graphs come from the work blocks in each computer's latest report.

It also flags:

- time counted on two computers at once;
- long blocks without breaks;
- lines changed without a prompt;
- very many lines per hour;
- days over 14 hours.

A flag is a reason to ask, not proof.

### Bans

A ban lasts until someone lifts it. It always has a reason, which only reviewers see.

During a ban:

- The site takes nothing new from the person: no syncs, uploads, or cloud events.
- `helios sync`, their dashboard, and their settings say they are banned until a reviewer lifts it, but not why.
- They can still sign in and see what they had.
- The review app marks them in red.
- A banned reviewer can't review.

Someone below the level of the ban's issuer can't lift or replace it.

### API keys

Any reviewer can make API keys, under API keys in the app, for a script or bot.

- A key acts as its maker, at the level they hold when it is used.
- It stops working when they are removed or banned.
- It is shown once, in a popup. The site keeps only its hash.

Send it as a bearer token:

```
curl -H "Authorization: Bearer tdr_..." "https://your-site/api/review/person?slack=U012ABCDEF"
```

<a id="stats-api"></a>
## Stats API

Programs that credit hours, such as a You Ship, We Ship, read people's time here instead of taking submissions.

Call it with a review key, made under API keys in the review app:

- A reviewer's key sees project names only.
- A neoadmin's or superadmin's key also sees each project's key, such as `github.com/you/site`.

```
curl -H "Authorization: Bearer tdr_..." "https://your-site/api/review/stats?slack=U012ABCDEF&start=2026-01-01&end=2026-03-31"
```

| Parameter | Meaning |
| --- | --- |
| `slack` | The person's Slack ID. Neoadmins and superadmins may send `id`, the account number, instead. |
| `start`, `end` | Optional. Days, such as `2026-01-31`, on the person's own clock, inclusive. Default: all time. |
| `project` | Optional. Project names, comma-separated, or keys for neoadmins and superadmins. Default: every project. |
| `flags` | Optional. `true` reads the records behind the answer, at most 400 days, and lists flags to look at. |

Answer:

| Field | Contents |
| --- | --- |
| `person` | `slack_id`, `name`, `created_at`, and `deleted_at`. |
| `ban` | `reason` and `at`, or `null`. |
| `witnessed_seconds`, `unwitnessed_seconds`, `prompts` | The person's three counts. |
| `projects` | Most witnessed time first. Each has `name`, `key`, the three counts, `first_day`, and `last_day`. |
| `days` | Each `date`, with the three counts. |
| `flags` | Only when asked for. Each has `kind` and `text`. |

Notes:

- Time on two projects at once counts once in the totals and is split equally between them. A person's projects add up to their total.
- The answer is up to the moment.
- The API only reports. The program decides which time to credit, whether unwitnessed time counts, and how to treat a ban or flag.

<a id="public-api"></a>
## Public API

Anyone with an account can read their own stats from a script, or let another site read them, for example to list your projects when you sign in there.

Make a read key under Settings, API. A read key:

- starts with `tdp_` and is shown once;
- can only read: no uploads, changes, or deletes;
- doesn't sync, and a sync key doesn't work here;
- reads nothing while your account is banned.

```
curl -H "Authorization: Bearer tdp_..." "https://your-site/api/public/v1/projects"
```

| Call | Returns |
| --- | --- |
| `GET /api/public/v1/me` | `name`, `slack_id`, `created_at`, `engaged_seconds` in the past year, and `synced_at`. |
| `GET /api/public/v1/projects` | `projects`, most time first. Each has `name`, `repo` (such as `github.com/you/site`, or `null` for a folder-only project), `engaged_seconds`, `first_active`, and `last_active`. |
| `GET /api/public/v1/days?since=2026-01-01` | `days`: each date with its `engaged_seconds`. `since` is optional. |
| `GET /api/public/v1/users/{handle}` | No key. Anyone's [public profile](dashboard.md#profile): `handle`, `joined` (YYYY-MM), `engaged_seconds` in the past year, `days`, `projects` (each with `name`, `repo`, and `engaged_seconds`), and `other_projects` (`count` and `engaged_seconds`). A private, banned, or unknown profile answers 404. May be cached for a minute. |
| `GET /api/public/v1/users/{handle}/badge.svg` | No key. A README badge of the profile's hours. Add `?project=` with a repository or project name the profile names for that project's hours. A private, banned, or unknown profile, or a project the profile doesn't name, answers 404. May be cached for 5 minutes. |

Notes:

- Times are Unix milliseconds.
- Answers are JSON. A refusal is plain text with its reason.
- Any site may call the API from the browser. It takes only the key, no cookies.
- Folders on your computer are never shown, only repositories.

<a id="sign-in-with-helios"></a>
## Sign in with helios

A site can get a read key without anyone pasting one.

**1. Send the person to your helios site:**

```
https://your-site/authorize?redirect_uri=https://example.com/callback&state=RANDOM&name=My+portfolio
```

They sign in if needed, see the site's address and what it will read, and choose Allow.

**2. Take the code.** They return to `redirect_uri` with `code` and your `state`, or with `error=access_denied` if they cancel. Check that `state` matches.

**3. Trade the code for a key** within 5 minutes, from your server or the browser:

```
curl -X POST https://your-site/api/public/v1/token \
  -d '{"code":"tdc_...","redirect_uri":"https://example.com/callback"}'
```

The answer is `{"key": "tdp_...", "token_type": "Bearer", "name": ..., "slack_id": ...}`. Use the key with the calls above.

Rules:

- A code works once, for the `redirect_uri` it was made for. Trading it twice also revokes its key.
- `redirect_uri` must use https, except on `localhost`.
- A site without a server should add PKCE: send `code_challenge`, the base64url SHA-256 of a random verifier, then send `code_verifier` with the code.
- The key shows under the person's Settings, API, named after your site. They can revoke it there.
- Each site keeps at most 5 keys per person. Another sign-in revokes the oldest.
- Banned accounts can't sign in.

<a id="hca-app"></a>
## Sign-in

1. Open Developer Apps on [auth.hackclub.com](https://auth.hackclub.com) and create an app with the `openid`, `profile`, and `slack_id` scopes.
2. Add `https://your-site/auth/callback` as its redirect URI.
3. Copy the app's client ID and client secret into the Worker's secrets.
4. Collect each superadmin's Slack user ID for `ADMINS`: in Slack, open their profile, choose ⋮, then Copy member ID.

<a id="hosting-cost"></a>
## Hosting cost

`node worker/scripts/cost-model.ts [prompts per hour]` prints the monthly bill from named inputs, at Cloudflare's prices of 2026-11-22. It also prints the cost of an account at every limit.

For 15,488 people logging 109,759 engaged hours a month, against a $500 limit:

| Prompts an hour | After a year | After three years |
| --- | --- | --- |
| 20 | about $10 a month | about $13 a month |
| 60 | about $27 a month | about $35 a month |

Storage:

- **R2:** every record, every report, and the account log's older rows, for good.
- **D1:** each person's newest few hundred log rows and the day totals. Day totals pass D1's 10 GB limit in about year 6, unless old days are folded into months.

The inputs are assumptions until measured against a real deploy.
