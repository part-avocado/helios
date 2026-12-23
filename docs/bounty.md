# Bounty evidence

These checks cover Hack Club's AI time tracking requirements. The examples show what Helios counts. They don't establish that an hour of credit equals an hour of productive effort.

| Requirement | What you can check | What remains open |
| --- | --- | --- |
| 1. Open source | The [repository license](https://github.com/part-avocado/helios/blob/main/LICENSE) is GNU AGPLv3. | |
| 2. Accurate time | Run `go test ./internal/timeline -run TestSharedProgressCases` for the [scoring examples](time.md), including midnight and long gaps. | Compare with independently timed human work. |
| 3. Self-improvement | Set a weekly project goal and compare weeks on the [dashboard](dashboard.md). | Do people return without rewards? |
| 4. Passive tracking | [Set up hooks](setup.md) and switch projects. The [progress examples](time.md) cover short sessions and switching between two projects. | Measure accuracy for people switching among five projects. |
| 5. Central site | [Sign in, connect a computer](dashboard.md#account), send a prompt and watch the dashboard. Check linked repositories and the [public profile](dashboard.md#profile), [on by default](https://github.com/part-avocado/helios/blob/main/server/db/migrations/0011_profiles.sql). | Live activity and synced totals can arrive separately. No latency guarantee. |
| 6. Privacy | [What leaves the computer](privacy.md) includes prompt fingerprints but not prompt text. | Closing an account leaves unsubmitted activity on the server. |
| 7. Models and tools | Try [Claude Code](claude-code.md), [Codex](codex.md) or the [JSON hook example](own-harness.md) for another harness. | Check whether people doing similar work get comparable credit across tools and languages. |
| 8. Windows, macOS and Linux | The [CI matrix](https://github.com/part-avocado/helios/blob/main/.github/workflows/ci.yml) runs on all three. | Measure overhead on a low-end Windows laptop. |
| 9. Trustworthy hours | Compare the same 30 prompts [with and without commits](time.md). The [GitHub check test](https://github.com/part-avocado/helios/blob/main/server/test/git_test.rb) covers a late push and an amended commit. | Neither a commit nor timely delivery measures attention. |
| 10. External audit | [Check a submission](run-server.md#audit) against frozen records. The [access test](https://github.com/part-avocado/helios/blob/main/server/test/external_audit_test.rb) grants access, recounts the hours and checks revocation. | Neoadmins can inspect every account. Removing access can't recall downloads. |
| 11. Hosting | Compare the [cost model](run-server.md#hosting-cost) with $500 per month for 15,488 active users logging 109,759 hours. | Verify the Rails deployment at that load. |

## Compare scoring rules

From the repository root, run `go run ./internal/benchmark/cmd/benchmark -baseline internal/benchmark/testdata/baseline.json`. This compares 22 synthetic cases with the saved results. The site approximation compares commit evidence, not the full Rails accounting pipeline.

The local rules and both experimental policies averaged 15m 44s of absolute error per case. Requiring a link between an edit and a commit cut some unattended credit, but also took another 1h 7m 30s from a three-hour debugging session with a handwritten fix. Neither alternative improved the average. These scenarios deliberately stress the rules. They don't estimate an average user's error.

For a human comparison, recruit 10 to 20 volunteers with consent and have someone else label each session before seeing the score. Count reading, thinking, testing and attentive watching as active. Mark time away as unattended and exclude ambiguous intervals from the comparison. Use pseudonyms and relative timestamps in the [dataset format](https://github.com/part-avocado/helios/blob/main/internal/benchmark/dataset.go). Keep the file outside the repository. Run `go run ./internal/benchmark/cmd/benchmark -data /path/to/cases.json` and share only aggregate errors and sample sizes.

## Compare coding tools

Run `go test ./cmd/helios -run TestHarnessParity -v`. Claude Code, Codex, Amp and Crush each credit 1,995 seconds in the long-reading case. Codex turn setup and copies of the user's message no longer count as replies that interrupt writing time.

The English nudge case gets 960 seconds in the first three tools and 1,290 in Crush, which lacks the prompt text needed for that check. All four give the Japanese nudge case 1,290 seconds. The short-nudge check recognizes English phrases only.

## Measure overhead

Run `go test -tags perf -run Perf -count=1 -timeout 30m -v ./cmd/helios`. Set `HELIOS_PERF_OUT` to a JSON file path to save results, and `HELIOS_PERF_PROFILE=full` for a larger repository and transcript set. The check uses a temporary folder and a local test site. It also tries an unreachable site and an unwritable folder.

In one Linux run with a year of synthetic logs, the routine hook took 6 ms at the median and 18 ms at the 95th percentile. The first sync took 271 ms at the median. These numbers don't predict performance on a 4 GB Windows laptop. Run the same check there and record the hardware and profile alongside the results.
