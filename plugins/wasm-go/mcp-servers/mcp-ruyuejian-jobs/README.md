# Ruyuejian Jobs & Exam Notices MCP Server（如约见招聘 · 招考）

Read-only access to active job postings in China, with a link back to each company's **official** career page, plus official civil-service / public-institution exam notices (公务员 / 事业单位招考).

Ruyuejian (Chinese name 如约见, https://www.ruyuejian.com) is an AI job-search and career-growth platform. This MCP server is its read-only data entry point: ask for a role, a city, a company, or an exam notice, and get real records instead of a URL list.

- Postings are collected **directly from company official career pages**, not from third-party job boards.
- Exam notices come **directly from the issuing government sites** (公务员主管部门 / 人社部门 / employers), never from aggregators. The same notice republished by several official sites is folded into one record (`sourceCount`).
- Data is **refreshed daily**, not in real time. Each record carries both the official publication time and the time Ruyuejian first indexed it.
- **No API key is required.** All seven tools here are public and read-only (matching the official npm package and hosted `/api/mcp` tool surface).

## Tools

| Tool | Arguments | What it returns |
| --- | --- | --- |
| `search_jobs` | `job_title`, `location`, `company_name`, `recruitment_type` (`social` / `campus`), `limit` (default 20, max 50), `offset` | Matching postings, newest first: title, company, city, category, experience/education, official career-page URL, official publication time, Ruyuejian job page and its `id` |
| `get_job_detail` | `id` (UUID from `search_jobs`) | Full responsibilities and requirements text from the official page, plus related postings from the same company and similar roles |
| `search_companies` | `job_title`, `location`, `recruitment_type` | Companies that currently have matching postings, ranked by open-role count: name, open-role count, hiring cities, Ruyuejian company page |
| `get_campus_timeline` | — | Current campus-hiring season totals (active companies / postings / new in 7 days) and per-company application windows with source URL and confidence |
| `search_exam_notices` | `exam_type`, `province`, `city`, `stage` (default `apply_open`), `q`, `sort` (`deadline` / `latest` / `relevance`), `limit` (default 20, max 50), `offset` | Official 公务员 / 事业单位 exam notices: title, type, region, organizer, recruit count, application window, admit-card / written-exam / interview dates, derived stage, applicant count and competition ratio only when officially published, official notice and application links, Ruyuejian notice page and its `id` |
| `get_exam_notice` | `id` (UUID from `search_exam_notices`) | Notice body (subject to the source's republication policy), timeline, official attachments, interview list and summary, related/referenced notices, topical campaign timeline, other official sources carrying the same notice, consultation phones |
| `match_exam_positions` | At least one of `education`, `major`, `politicalStatus`, `grassrootsYears`, `householdProvince`; plus `scope` (`open` default / `all`), `limit` (default 5, max 10), `offset` (default 0, max 100), `positions_limit` (default 20, max 50) | Three-state pre-screen per notice group (可报 / 不可报 / 需核对) with per-dimension reasons, verbatim position requirements, official notice link and Ruyuejian notice page (`utm_source=mcp_higress`); `majorSuggestions` when a major does not resolve; `truncated` marks the scan cap |

Notes on the data surface, kept deliberately small so results stay honest:

- `job_title` is a short keyword, not a sentence. It matches titles **and** descriptions, so a few hits may only mention the keyword in the body.
- `company_name` is a substring match — "Tencent" can also return Tencent Music.
- Internships are stored under `campus`; there is no separate `intern` value.
- Salary and skill tags are usually **not published** on official career pages, so they are not offered as filters and are often empty. An empty field is not evidence that no skill or salary range exists.
- `stage` and `daysLeft` on exam notices are **derived by Ruyuejian** from the application deadline, not official fields. `timePrecision` marks date-only fields; when it says `date`, no time of day is official.
- `recruitCount` carries a source: when the notice text states no total, the rendered output labels the figure as summed from the official position table (or as model-extracted). A labelled figure must be relayed **with** that label and never presented as a number quoted from the notice.
- For exam notices with `stage=apply_closed` or `exam_done`, pass `sort=latest`; the default deadline ordering only covers deadlines in the next 30 days and would otherwise drop closed notices.
- `match_exam_positions` is a literal-condition pre-screen of position tables, not eligibility advice or an official decision: both 可报 and 需核对 require confirming the official notice and the recruiting authority's consultation phone, and the disclaimer must be shown. Criteria are used only to compute the response and are not stored by Ruyuejian; at least one criterion is required. An unresolved major returns `majorSuggestions` rather than silently substituting a catalog entry; `truncated=true` means counts are partial lower bounds.
- An empty result means *no records match* — it is not an API failure.

## Anti-hallucination behaviour

Every tool result starts with the data-source line and ends with an explicit instruction: use only the returned records, cite the official URL, quote dates exactly as returned, and if a link is missing, say it is unavailable rather than inventing one. Error and quota responses are returned as machine-readable states (`JOBS_QUOTA_EXCEEDED`, `JOBS_CHANNEL_QUOTA_EXCEEDED`, `JOBS_ACCESS_DENIED`, `EMPTY_CRITERIA`, `OFFSET_LIMIT`, `NOT_FOUND`) with copy that tells the model to report the failure instead of substituting other data. Delisted exam notices are reduced to a title-and-source shell; the model is instructed not to describe their former content.

## Quota

No API key is required. The two `config` fields in `mcp-server.yaml` carry a publisher-issued channel identifier, so Hub traffic is accounted as one authorized Ruyuejian channel instead of a shared anonymous bucket. **Leave them as shipped — there is nothing for the end user to register or paste.**

If the channel identifier is left empty, the tools still work, under the anonymous allowance of 1,000 requests / 6,000 result rows per day per source IP; a busy day can then surface `JOBS_QUOTA_EXCEEDED`. Exam notices use a separate allowance, so browsing notices does not consume the job-search quota (the error codes are shared). Users can register for free at https://www.ruyuejian.com/mcp for a much larger allowance, or run the official server directly:

```json
{
  "mcpServers": {
    "ruyuejian-jobs": {
      "url": "https://www.ruyuejian.com/api/mcp"
    }
  }
}
```

The direct endpoint counts the quota per end-user IP and returns the full structured contract (`contractVersion` / `status` / `meta` / `agentInstructions`). A stdio variant is also published: `npx ruyuejian-jobs-mcp`.

## Getting your SSE URL from mcp.higress.ai

1. Open https://mcp.higress.ai and find **ruyuejian-jobs**.
2. Copy the generated access URL, in the form `http://mcp.higress.ai/ruyuejian-jobs/{generated-key}`.
3. Paste it into your MCP client:

```json
{
  "mcpServers": {
    "ruyuejian-jobs": {
      "url": "http://mcp.higress.ai/ruyuejian-jobs/{generated-key}"
    }
  }
}
```

## Example prompts

- "What jobs are open in Shanghai for a risk-control / security engineer?"
- "Which companies are hiring algorithm roles in China right now, and how many roles does each have?"
- "ByteDance campus hiring for 2027 — when does the application window close?"
- "Give me the official application link for this posting."
- "Which Guangdong civil-service exams are open for applications right now?"
- "Show me the official notice and application deadline for this 事业单位 posting."
- "I have a bachelor's in Computer Science and Technology and Guangxi household registration — which open exam positions can I apply for?"

## References

- Product page: https://www.ruyuejian.com/mcp
- OpenAPI document for the underlying REST endpoints: [`api.json`](./api.json)
- Server configuration: [`mcp-server.yaml`](./mcp-server.yaml)
- Source repository: https://github.com/aaron20032/ruyuejian-jobs-mcp
- npm package: https://www.npmjs.com/package/ruyuejian-jobs-mcp

Brand disambiguation: Ruyuejian (如约见, domain `ruyuejian.com`) is unrelated to ride-hailing or local-dating products with similar Chinese names.
