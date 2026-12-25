# Running a server

The site is a Ruby on Rails app in the `server` folder of the [repository](https://github.com/part-avocado/helios), serving the pages in `site`. It keeps:

- a database of summaries;
- every report and record, in a folder or a bucket;
- each account's newest records, pushed to open dashboards as they arrive.

Run it in two ways:

- [With Docker](#docker), anywhere: one container, SQLite database and files on a volume.
- [On Cloudflare](#cloudflare): a Worker runs the same image as a container, with its data in D1 and R2.

<a id="run-locally"></a>
## Run locally

You need Ruby 3.4 and Node.js 22.18 or later.

```
cd server
bundle install
cd ../worker
npm install
npm run dev
```

The first `npm run dev` copies `.dev.vars.example` to `.dev.vars`: every visitor is signed in as the Slack user ID in `DEV_LOGIN`, on localhost only, as a superadmin. Open the printed address and follow the setup steps.

To see the dashboard and the review app with data, run `npm run seed` in another terminal while the site runs. It adds made-up people and three weeks of their records, some scripted to fire the review checks. Run it again for more, or `npm run seed -- --people 20 --days 30`.

<a id="docker"></a>
## Deploy with Docker

The `Dockerfile` at the top of the repository builds the site into one image:

```
docker build -t helios .
docker run -d -p 8080:8080 -v helios:/data --env-file helios.env helios
```

Put the [settings](#settings) in `helios.env`, one `NAME=value` per line. You need at least `SESSION_SECRET`, `HCA_CLIENT_ID`, `HCA_CLIENT_SECRET`, and `ADMINS`; until then, the site says it isn't set up.

Or run the whole site from one file, without the repository: copy [`compose.yaml`](https://github.com/part-avocado/helios/blob/main/compose.yaml) into an empty folder, put the settings in a `.env` beside it, and run `docker compose up -d`. Compose builds the image from the repository on GitHub and keeps the data on a `helios` volume. `HELIOS_PORT` changes the port it listens on, 8080 by default.

Everything the site keeps is under `/data`: the SQLite database and every report and record. Keep it on a volume and back it up.

- Run one container per site; each account's records are kept in order inside that one process.
- Put it behind a proxy that serves HTTPS and sets `X-Forwarded-Host` and `X-Forwarded-Proto`.
- New versions apply their database migrations when they start.

| Docker setting | Meaning |
| --- | --- |
| `PORT` | The port it listens on. Defaults to 8080. |
| `DATABASE_PATH` | The SQLite database. Defaults to `/data/helios.sqlite3`. |
| `STORAGE_PATH` | The folder for reports and records. Defaults to `/data/objects`. |
| `STORAGE_BUCKET` | Optional. Keep reports and records in an S3-compatible bucket, such as R2, instead. Also set `STORAGE_ENDPOINT`, `STORAGE_ACCESS_KEY_ID`, `STORAGE_SECRET_ACCESS_KEY`, and, if it needs one, `STORAGE_REGION`. |

<a id="cloudflare"></a>
## Deploy to Cloudflare

The Worker in the `worker` folder serves the pages that need no account straight from `site`, and passes everything else to one [container](https://developers.cloudflare.com/containers/) running the same image. Its data lives in the Worker's D1 database and R2 bucket, so a container that sleeps or restarts loses nothing. You need a Cloudflare account on the Workers Paid plan; containers need it.

### Put it online

Connect the repository to Cloudflare. Nothing to install.

1. In the Cloudflare dashboard, open Workers & Pages, Create, Import a repository. Choose your fork of the [repository](https://github.com/part-avocado/helios).
2. Name the Worker `helios`. Set root directory `worker`, build command `npm ci`, deploy command `npm run deploy`. Save and deploy: the first deploy builds the image and creates the D1 database, its tables, and the R2 bucket. Until you add the secrets, the site says it isn't set up.
3. Create a Hack Club Auth app as in [Sign-in](#hca-app): scopes `openid`, `profile`, and `slack_id`; redirect URI `https://<worker>.<your-subdomain>.workers.dev/auth/callback`. Cloudflare shows the address under the Worker's Settings, Domains & Routes.
4. Under the Worker's Settings, Variables and Secrets, add secrets: `SESSION_SECRET` (any long random text), `HCA_CLIENT_ID`, `HCA_CLIENT_SECRET`, and `ADMINS`. Later deploys keep them. The container gets every variable and secret of the Worker.

If the deploy fails:

- **Bucket:** turn on R2 for your Cloudflare account, once, under R2 in the dashboard.
- **D1 or R2 permissions:** open the Worker's Settings, Builds, and give its API token D1 Edit and Workers R2 Storage Edit access.

### Deploy from your computer

In `worker`, run `npx wrangler login`, then `npm run deploy`. Docker must be running, to build the image. Add secrets in the dashboard or with `npx wrangler secret put <NAME>`.

> [!IMPORTANT]
> Deploy with `npm run deploy`, not `npx wrangler deploy` alone: it applies the D1 migrations before the new code goes live. Deploying by hand? Run `npx wrangler d1 migrations apply DB --remote` first.

The migrations are in `server/db/migrations`; new code expects the columns they add. Without them, saving records fails and they wait until the migrations run.

### Moving from the Worker-only site

Before the Rails app, each account's newest records waited in a Durable Object for up to 10 minutes before they were written to R2. Deploying the Rails app deletes those Durable Objects. Deploy when no one has synced for 10 minutes, or records sent in the 10 minutes before are lost.

<a id="settings"></a>
## Settings

These apply to both ways of running it: on Cloudflare, the Worker's variables and secrets; with Docker, the container's environment.

| Setting | Meaning |
| --- | --- |
| `SESSION_SECRET` | Signs sign-in cookies. Changing it signs everyone out. |
| `HCA_CLIENT_ID`, `HCA_CLIENT_SECRET` | Your Hack Club Auth app. |
| `ADMINS` | Slack user IDs of the superadmins, comma-separated. They add every other reviewer in [the review app](#review-app). |
| `AVATAR_LOOKUP` | Where profile pictures are looked up by Slack ID. Defaults to `https://cachet.dunkirk.sh`. Empty turns it off. |
| `SLACK_TOKEN` | Optional secret. A Slack bot token with `users:read`. The site names people by their Slack username, which only Slack gives, so without it the site shows Slack IDs where it names people. With it, pictures come from Slack first, then from `AVATAR_LOOKUP`, and a username not found at sign-in is looked up again each hour. |
| `GITHUB_TOKEN` | Optional secret. Lets the hourly check ask GitHub which claimed commits exist. Without it, commits are linked but not checked, and the review app says so. |
| `LINEAR_API_KEY` | Optional secret. Files each problem report (**Report a problem** on the site, `helios report`) as a Linear issue. Without it or `LINEAR_TEAM`, the site's **Report a problem** links to GitHub issues. |
| `LINEAR_TEAM` | Optional variable. The key of the Linear team that gets reports, such as `HEL`. |
| `LINEAR_LABELS` | Optional variable. Labels for each report, comma-separated, such as `Bug, From users`. Labels Linear doesn't have are skipped and logged. |
| `MIN_VERSION` | Optional variable, such as `v0.6.0`. Older versions are told to run `helios update` and can't sync until they do. Empty accepts every version. Raise it only when a fix needs it: records held back on those computers arrive too late to be credited. |
| `UPLOAD_BURST` | Uploads one account may send at once: 1,000, refilled one a second. |
| `RECENT_RECORDS_PER_DAY` | Records dated in the last two days, per account per day: 30,000. |
| `OLD_RECORDS_PER_DAY` | Older records per account per day: 100,000, enough for a first sync of a year. Raise it to import more. |
| `REPORT_BYTES_PER_DAY` | Optional variable. Bytes of signed reports per account per day: 256 MB when empty; past it, the site answers 429. For reports that fail the signature check, only each account's newest 20 are kept in full. |

About the three upload limits:

- Past a limit, the site answers 429 with `Retry-After`, and helios keeps the records to send later.
- The defaults are about ten times the heaviest honest use.
- Records held back over 5 minutes arrive late and aren't credited, so lower the limits with care.

Also:

- On Cloudflare, change secrets later in the dashboard. To use your own domain, add a [custom domain](https://developers.cloudflare.com/workers/configuration/routing/custom-domains/) to the Worker and use it in the redirect URI.
- Cloudflare accepts uploads up to 100 MB.
- An account may send 5 problem reports a day, and the whole site 200. The site keeps only the count.

<a id="review-app"></a>
## The review app

Reviewers use the app at `/review/` (API under `/api/review/`), linked as Review in the top bar.

### Levels

| Level | Who | Access |
| --- | --- | --- |
| Superadmin | The Slack IDs in `ADMINS`. | Everything below. Add or remove neoadmins. Read the site's [stats](#site-stats). |
| Neoadmin | Added by a superadmin. | Read every account: computers, projects, and a log of every report sent, with what each held, which days and projects changed, and the original report. Add and remove reviewers. Ban people. |
| Reviewer | Added by a neoadmin or superadmin. | Look up a person by Slack ID, or open a submission link, and read the hours they [submitted](dashboard.md#submit), also through the [Submissions API](#submissions-api). Nothing else. |

### Add or ban someone

Look up their Slack ID, then use the Access panel to set a level or the Bans panel to ban. This works even if they've never signed in.

No one can add, remove, or ban someone at their own level or above.

The Reviewers and Bans pages list everyone with a level and every ban.

<a id="site-stats"></a>
### Site stats

Superadmins see the whole site's numbers under Stats, or from `GET /api/review/overview`:

- total hours and users;
- average hours per person and per project. A project two people share counts once for each;
- average and median session. A session is one person's work, on any project, without a 15-minute break;
- average block length and % active.

These numbers, users and total hours included, count only accounts with 50 or more total hours. Deleted accounts are left out, and so are banned ones until the ban is lifted.

<a id="audit"></a>
### Check a submission with an external auditor

Start with **Reviewer** for frozen totals and the daily breakdown. This lets the auditor read other people's submissions too. The link identifies a submission; it doesn't grant access.

> [!WARNING]
> Only a superadmin can grant **Neoadmin** for raw records, commit checks and account history. This gives access to **every account**, including unsubmitted activity and original reports. Neoadmins can also manage reviewers, grant platform access and ban people. If that's too much access, have an existing admin check the records.

1. Rehearse on an isolated site with separate superadmin, submitter and auditor accounts. Don't use a shared `DEV_LOGIN`. Have the submitter sync a test project with a live session, an imported session and a known nonempty commit, then [submit it](dashboard.md#submit) and copy the link. Keep another project unsubmitted.
2. In `/review/`, look up the auditor's Slack ID. Under **Access**, select **Reviewer** and choose **Add**. In the auditor's session, open the link. Check the person, project, dates and previous submission. Add up **By day** separately for **Witnessed** and **Imported**. Compare exact seconds and each day's [rules](time.md#rules) in the [Submissions API](#submissions-api). The auditor shouldn't see the other project's private history or be able to download records.
3. If approved, have the superadmin change the auditor's level to **Neoadmin**. Reopen the link and choose **Download** beside **Records**. Compare the unmodified file's SHA-256 with **Records SHA-256** and count its JSON lines. A match checks the saved copy, not whether the activity happened as reported.
4. Group records by tool and session, sort by `t`, and compare each prompt and reply with `arrived` using the [delivery rules](time.md#witnessed). In the [submission test](https://github.com/part-avocado/helios/blob/main/server/test/submissions_test.rb), four records for `orbit` give 180 witnessed seconds (noon to 12:03) and 120 imported seconds (13:00 to 13:02, received three days later). The four minutes on `kite` are absent.
5. The four-record example has no commit. In your test submission, check the commit record (`sha`, `t`, `added`, `removed`) against the repository. Follow **Person**, open the project and compare **Commits** with the submission. That panel uses the latest reports, so note any missing or replaced commits and whether GitHub checked them.
6. When finished, have the superadmin choose **Remove access** and confirm. In the auditor's session, reload the link and retry the submission, records and stats API reads. Check that none returns protected data, including with any review key made during the test. Removal deletes those keys, but can't recall downloads.

Record any difference you can't explain. A single project's download can omit other projects that shared time or affected the daily cap, and records outside the submission window can affect credit at its edges. A matching commit doesn't establish who did the work or how long it took.

### Project activity

Each person's page has a Project activity panel. For one project at a time, it graphs, from each computer's latest report:

- engaged time and lines added and removed per day;
- the times of the week they work;
- each work block's length against its engaged share.

It also flags:

- time double counted on two computers;
- long blocks without breaks;
- lines changed without a prompt;
- very many lines per hour;
- days over 14 hours.

A flag is a reason to ask, not proof.

### Tools for reviewing fast

- **Search (⌘K or Ctrl K):** jump to a person, one of the open person's projects, or an action. Shift-Enter on a project, or `A` on its page, adds it to the tally.
- **Filter and order projects:** on a person's page, press `/` to filter their projects by name, and pick an order. Recently opened people are listed on Home.
- **Step through projects:** on a project, `[` and `]` go to the previous and next one, and `U` goes back to the person.
- **Time tally (`T`):** adds up engaged time across any of a person's projects. Set a window for all of them, trim each project to its own window, and cut stretches out, by typing times or by dragging across a project's strip (Shift-drag keeps only that stretch). Time on two projects at once can be counted once. Copy the total in hours, or a summary to paste. The tally lives in the browser tab only; nothing is saved or sent.
- **Cut on the chart (`C` on a project):** drag across the project's chart to cut that stretch from the tally, with every series in view; Shift-drag keeps only that stretch. The chart hatches each cut with the time it takes out and a button to undo it, and dims time outside the project's window. `Esc` leaves cut mode.
- `?` lists every shortcut.

### Bans

A ban lasts until someone lifts it. It needs a reason, which only reviewers see.

While banned, a person:

- can't send anything new: no syncs, uploads, or cloud events;
- is told they're banned by `helios sync`, their dashboard, and settings, but not why;
- can still sign in and see their existing stats;
- is marked in red in the review app;
- can't review, if they're a reviewer.

Only someone at or above the level of whoever issued a ban can lift or replace it.

### API keys

Any reviewer can make API keys for a script or bot, under API keys in the app.

- A key acts as its maker, at their current level.
- It stops working if they're removed or banned.
- It's shown once. The site keeps only its hash.

Send it as a bearer token:

```
curl -H "Authorization: Bearer tdr_..." "https://your-site/api/review/person?slack=U012ABCDEF"
```

<a id="submissions-api"></a>
## Submissions API

Programs that credit hours, such as a You Ship, We Ship, read the hours people [submit](dashboard.md#submit). A person submits a project on the site and pastes its link, such as `https://your-site/review/#/submission/rzNPxYE1modL8ngG`, into the program's form.

Use a review app API key. A reviewer's key sees project names only; a neoadmin's or superadmin's also sees each project's key, such as `github.com/you/site`.

```
curl -H "Authorization: Bearer tdr_..." "https://your-site/api/review/submissions/rzNPxYE1modL8ngG"
curl -H "Authorization: Bearer tdr_..." "https://your-site/api/review/submissions?slack=U012ABCDEF"
```

| Call | Returns |
| --- | --- |
| `GET /api/review/submissions/{id}` | `person` (`slack_id`, `name`, `created_at`, `deleted_at`), `ban` (`reason` and `at`, or `null`), `submission`, and `earlier`: the same project's earlier submissions. |
| `GET /api/review/submissions?slack=` | `person`, `ban`, and `submissions`, newest first. Neoadmins and superadmins may send `id`, the account number, instead. |
| `GET /api/review/submissions/{id}/records` | Neoadmins and superadmins only. The records the submission counted, one JSON object per line, whose SHA-256 is `records_sha256`. |

A submission has `id`, `link`, `project`, `submitted_at`, `from` (the previous submission of the project, or `null` for the first), `first_day`, `last_day`, `witnessed_seconds`, `unwitnessed_seconds`, `prompts`, `days` (each `date` with the three counts and `rules`, the version of the counting rules that worked it out), `records`, and `records_sha256`.

Notes:

- A submission never changes, and is never counted again under newer rules. Records dated before a person's latest submission can't be changed by a forced sync, and each submission covers only the time after the project's previous one, so no time is submitted twice.
- [Imported time](time.md#witnessed) is `unwitnessed_seconds`. The program decides whether it counts.
- Times are Unix milliseconds. Days are on the person's own clock.

<a id="stats-api"></a>
## Stats API

Neoadmins and superadmins read everyone's logged time here, submitted or not, such as to check a submission. A reviewer's key is refused: reviewers read [submissions](#submissions-api).

```
curl -H "Authorization: Bearer tdr_..." "https://your-site/api/review/stats?slack=U012ABCDEF&start=2026-01-01&end=2026-03-31"
```

| Parameter | Meaning |
| --- | --- |
| `slack` | The person's Slack ID. It answers for the account the Slack ID has now, or without one, the latest deleted account that had it. Or `id`, the account number, which also reaches a deleted account. |
| `start`, `end` | Optional. Days, such as `2026-01-31`, on the person's own clock, inclusive. Default: all time. |
| `project` | Optional. Project names or keys, comma-separated. Default: every project. |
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

- Time on two projects at once counts once, split equally between them, so projects add up to the total.
- Answers are up to date.
- The API only reports. Credit [submitted hours](#submissions-api), which don't change; logged time can.

<a id="public-api"></a>
## Public API

Read your own stats from a script, or let another site read them, for example to list your projects when you sign in there.

Make one under Settings, API: name it and choose **New read key**. A read key:

- starts with `tdp_` and is shown once;
- can only read, not upload, change, or delete;
- can't sync, and a sync key doesn't work here;
- reads nothing while your account is banned.

```
curl -H "Authorization: Bearer tdp_..." "https://your-site/api/public/v1/projects"
```

| Call | Returns |
| --- | --- |
| `GET /api/public/v1/me` | `name`, `slack_id`, `created_at`, `engaged_seconds` in the past year, and `synced_at`. |
| `GET /api/public/v1/projects` | `projects`, most time first. Each has `name`, `repo` (such as `github.com/you/site`, or `null` for a folder-only project), `engaged_seconds`, `first_active`, and `last_active`. |
| `GET /api/public/v1/days?since=2026-01-01` | `days`: each date with its `engaged_seconds`. `since` is optional. |
| `GET /api/public/v1/users/{handle}` | No key. Anyone's [public profile](dashboard.md#profile): `handle`, `avatar` (the picture's path on this site, or `null` if there is none or its owner hid it), `joined` (YYYY-MM), `engaged_seconds` in the past year, `days`, `projects` (each with `name`, `repo`, and `engaged_seconds`), and `other_projects` (`count` and `engaged_seconds`). A private, banned, or unknown profile answers 404. May be cached for a minute. |
| `GET /api/public/v1/users/{handle}/badge.svg` | No key. A README badge of the profile's hours. Add `?project=` with a repository or project name the profile names for that project's hours. A private, banned, or unknown profile, or a project the profile doesn't name, answers 404. May be cached for 5 minutes. |
| `GET /api/public/v1/cards/{id}.svg` | No key. A [project card](dashboard.md#project-cards) as an image. Its page is `/c/{id}`. A removed card, or one whose owner is banned or deleted, answers 404. May be cached for 5 minutes. |

Notes:

- Times are Unix milliseconds.
- Answers are JSON. A refusal is plain text with its reason.
- Any site can call the API from the browser. It uses only the key, no cookies.
- Folders on your computer are never shown, only repositories.

<a id="sign-in-with-helios"></a>
## Sign in with helios

A site can get a read key without anyone pasting one.

**1. Send the person to your helios site:**

```
https://your-site/authorize?redirect_uri=https://example.com/callback&state=RANDOM&name=My+portfolio
```

They sign in if needed, see which site is asking and what it will read, and choose Allow.

**2. Get the code.** They return to `redirect_uri` with `code` and your `state`, or `error=access_denied` if they cancel. Check that `state` matches.

**3. Exchange the code for a key** within 5 minutes, from your server or the browser:

```
curl -X POST https://your-site/api/public/v1/token \
  -d '{"code":"tdc_...","redirect_uri":"https://example.com/callback"}'
```

The answer is `{"key": "tdp_...", "token_type": "Bearer", "name": ..., "slack_id": ...}`. Use the key with the calls above.

Rules:

- A code works once, for the `redirect_uri` it was made for. Using it twice also revokes its key.
- `redirect_uri` must use https, except on `localhost`.
- A site without a server should add PKCE: send `code_challenge`, the base64url SHA-256 of a random verifier, then send `code_verifier` with the code.
- The key shows under the person's Settings, API, named after your site. They can revoke it there.
- Each site gets at most 5 keys per person. Another sign-in revokes the oldest.
- Banned accounts can't sign in.

<a id="hca-app"></a>
## Sign-in

1. Open Developer Apps on [auth.hackclub.com](https://auth.hackclub.com) and create an app with the `openid`, `profile`, and `slack_id` scopes.
2. Add `https://your-site/auth/callback` as its redirect URI.
3. Copy the app's client ID and client secret into the site's settings.
4. Collect each superadmin's Slack user ID for `ADMINS`: in Slack, open their profile, choose ⋮, then Copy member ID.

<a id="hosting-cost"></a>
## Hosting cost

For 15,488 people logging 109,759 hours a month, the estimated Cloudflare bill stays below $500 at both rates. **At 60 prompts an hour, peak demand exceeds one basic container's CPU capacity.** The estimate doesn't include resizing it.

| Prompts an hour | Monthly bill, year 1 | Monthly bill, year 3 | D1 storage, year 3 | Peak CPU demand |
| --- | --- | --- | --- | --- |
| 20 | $61 | $61 | 1.87 GB | 29% |
| 60 | $258 | $258 | 4.89 GB | 156% |

The December 23, 2026 sample used the Rails app with local D1 and R2, 12 synthetic accounts per rate, an hour of warm-up and two measured hours per account. D1 writes cost the most. The model assumes steady monthly demand and estimates peak traffic, review visits, logging and Cloudflare CPU usage. Days with many projects may need more storage. Plan to archive old days before D1 reaches 8 GB of its 10 GB limit.

From `worker/`, run `node scripts/cost-model.ts` for the breakdown or add `--json` for the measurements, assumptions and dated price sources. To replace `scripts/usage.json` with a new local sample, install the [local dependencies](#run-locally) and run `node scripts/usage.ts --accounts 12 --hours 2`. Compare with actual bills before sizing a deployment.
