---
name: Dynamic segment campaign targeting
overview: 'Add dynamic segment targeting to campaigns: store a subscriber filter (conditions) on the campaign and evaluate it at send time so the recipient set is "who matches the condition right now" rather than a fixed list. Clone keeps the same filter so no re-tagging is needed.'
todos: []
isProject: false
---

# Dynamic segment (filter) for campaign targeting

## Goal

- **Today:** Campaign target = one or more **lists**. Recipients = everyone on those lists (by subscription status). Static.
- **Need:** Campaign target = lists **+ optional dynamic filter** (e.g. "registered in last 30 days AND no purchase"). At **send time** the system re-evaluates the condition and sends only to subscribers who match **then**. Cloning a campaign copies the filter, so the next run automatically includes/excludes people without re-tagging.

## Behavior

- **Segment = filter on top of lists:** "From selected list(s), send only to subscribers who match these conditions." Conditions are evaluated when the campaign runs (and when computing "to_send" for the campaign).
- **Clone:** Clone campaign copies list selection and the subscriber filter. The cloned campaign sends to the same segment **definition** (re-evaluated at its run time).

## Implementation

### 1. Store filter on campaign

- **Schema:** Add nullable column to `campaigns` to hold the filter used at send time.
- Option A: `subscriber_filter TEXT NULL` — store a single SQL WHERE expression (same style as Subscribers page advanced query), validated and allowlisted.
- Option B: `subscriber_filter JSONB NULL` — store structured conditions (field, operator, value, logic); backend converts to SQL when running (aligns with [visual_query_builder_for_campaign_filters_4a5d144d.plan.md](.cursor/plans/visual_query_builder_for_campaign_filters_4a5d144d.plan.md)).
- **Recommendation:** Start with **Option A** (TEXT) so you can ship "advanced" segment (SQL) quickly and reuse existing validation/dry-run from `models.Queries.compileSubscriberQueryTpl`. Add structured + visual builder later (per existing plan).

**Files:** New migration (e.g. `internal/migrations/` or schema change), [schema.sql](schema.sql). Update [models/campaigns.go](models/campaigns.go) and campaign create/update/clone in [internal/core/campaigns.go](internal/core/campaigns.go) and [queries/campaigns.sql](queries/campaigns.sql) (create, update-campaign, get-campaign\*, next-campaign logic).

### 2. Apply filter when fetching campaign subscribers (send time)

- **Today:** [next-campaign-subscribers](queries/campaigns.sql) selects subscribers from `subscriber_lists` + lists for the campaign with a fixed WHERE (list membership, status, blocklisted, optin). No filter.
- **Change:** When a campaign has `subscriber_filter` set:
- **Validation:** Reuse the same pattern as subscriber query: validate the expression (allowlist subscribers.\* and safe operators, or dry-run) so it cannot contain arbitrary SQL (e.g. DELETE, subqueries on other tables). Reuse or mirror [models/queries.go](models/queries.go) `compileSubscriberQueryTpl` / dry-run.
- **Execution:** The batch that fetches "next" subscribers must add `AND (subscriber_filter)` to the inner subscriber selection. Because the condition is dynamic per campaign, the prepared statement `NextCampaignSubscribers` cannot take the filter as a bound parameter (SQL fragment). So:
- Either add a **template** query (e.g. `next-campaign-subscribers-tpl`) with a placeholder `%filter%` (default `TRUE`), build the query string by substituting the validated filter, then run it with the same params (campaign_id, type, last_id, max_id, list_ids, limit).
- Or build the full SQL in Go when `subscriber_filter != ""` and execute; when empty keep using the existing prepared statement.
- **Where:** [cmd/manager_store.go](cmd/manager_store.go) `NextSubscribers` today loads running campaign and list IDs then calls `NextCampaignSubscribers`. It must load the campaign’s `subscriber_filter` (e.g. from `get-running-campaign` or a separate field). If filter present: call a path that builds and runs the filtered query; else: existing prepared stmt.

**Files:** [queries/campaigns.sql](queries/campaigns.sql) (get-running-campaign + new template or variant), [cmd/manager_store.go](cmd/manager_store.go), [models/queries.go](models/queries.go) (if adding a template + validation helper for campaign filter).

### 3. to_send and counts

- **to_send** is currently computed from list membership (and optin status) in [next-campaigns](queries/campaigns.sql) (counts CTE). When a campaign has a subscriber filter, the count of recipients should be "subscribers on campaign lists who match the filter."
- Either: add a separate step when a campaign has a filter — run a count query that applies the same filter and lists (and status rules) and use that for `to_send` before starting the campaign; or extend the existing counts logic to support an optional filter (e.g. template with %filter%). This keeps the UI "to send" number accurate for segment campaigns.

**Files:** [queries/campaigns.sql](queries/campaigns.sql), [internal/manager/pipe.go](internal/manager/pipe.go) or wherever campaign is started and to_send is set.

### 4. API and clone

- **Create/Update campaign:** Accept optional `subscriber_filter` (string). Validate (same as subscriber query) and persist. If storing in a new column, add to create/update statements and GET responses.
- **Clone campaign:** When cloning, copy `subscriber_filter` from the source campaign so the new campaign targets the same segment definition (evaluated at clone’s send time).

**Files:** [cmd/campaigns.go](cmd/campaigns.go) (create, update, clone), [queries/campaigns.sql](queries/campaigns.sql), API request/response structs.

### 5. UI (minimal for "dynamic segment")

- **Campaign form:** Add an optional "Filter subscribers" section:
- At least an **advanced** mode: text field for a SQL WHERE expression (same semantics as Subscribers page), with link to docs and a "Validate" or "Preview count" button.
- Optional: later add the visual builder (from the existing plan) and store either structured JSON or generated SQL.
- **Clone:** No change needed if clone API copies `subscriber_filter`; the cloned campaign form will show the same filter.

**Files:** [frontend/src/views/Campaign.vue](frontend/src/views/Campaign.vue), [frontend/src/api/index.js](frontend/src/api/index.js) if needed.

### 6. Security and validation

- **Allowlist:** Only allow expressions that reference `subscribers` (and optionally `subscriber_lists`) and safe operators. Reuse or mirror existing subscriber-query validation and dry-run (read-only test execution) so that arbitrary SQL (e.g. writes, other tables) is rejected.
- **Performance:** Optional: limit length of `subscriber_filter` and/or complexity (e.g. number of conditions) to avoid expensive expressions at send time.

## Optional later: saved segments

- Add a `segments` table (name, list_ids optional, filter_expression or filter_json, created_at, etc.). Campaign could reference `segment_id` instead of (or in addition to) inline `subscriber_filter`. At send time resolve segment to its filter and lists and evaluate. Then "clone campaign" still needs to copy segment reference or inline filter so behavior is unchanged.

## Summary

| Area          | Change                                                                                       |
| ------------- | -------------------------------------------------------------------------------------------- |
| Schema        | Add `campaigns.subscriber_filter` (TEXT NULL)                                                |
| Send pipeline | When filter set, fetch subscribers with list + filter; validate filter like subscriber query |
| to_send       | Count with same filter when present                                                          |
| API           | Create/Update/Clone accept and return `subscriber_filter`                                    |
| UI            | Optional "Filter subscribers" (advanced SQL first; visual later) on campaign form            |

This gives you **dynamic lists** (segment = conditions evaluated at send time) and **clone without re-tagging** (filter is copied with the campaign).
