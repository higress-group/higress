# SupaBird MCP Server

[SupaBird](https://supabird.io) is a social media growth agent: it finds viral content, writes posts in your voice, and schedules them across X, LinkedIn, Threads, Bluesky, Instagram and TikTok. This MCP server exposes the [SupaBird REST API](https://api.supabird.io/v1/docs) (OpenAPI spec: https://api.supabird.io/v1/openapi.json) to AI agents, generated with [openapi-to-mcpserver](https://github.com/higress-group/openapi-to-mcpserver).

## Features

- **Schedule posts and threads**: `createPost` (schedule for a time or the next free posting slot), `scheduleDraft`, `unschedulePost`
- **Drafts and saved posts**: `createDraft`, `listDrafts`, `listSavedPosts`
- **Post ideas in your style**: `generateIdeas` (runs as a job, poll with `getJob`)
- **Posts**: `listScheduledPosts`, `listPublishedPosts`, `getPost`
- **Accounts**: `getMe`, `listSocialSets`, `listSocials`
- **Media**: `createMedia`, `getMedia`
- **Analytics and posting slots**: `getOverviewAnalytics`, `getDailyReport`, `listPostingSlots`, `createPostingSlot`, `updatePostingSlot`, `deletePostingSlot`

22 tools in total. Rate limits: 60 requests per minute and 20 writes per minute per key.

## Get an API key

1. Create a SupaBird account at https://supabird.io (a Pro plan or free trial is required for API access).
2. In the SupaBird app open **Profile → API & Apps** and create an API key (it starts with `sb_live_` and is shown once).

## Generate the MCP URL

On the Higress MCP Server page, log in and enter the API key as the Bearer token to generate your URL.

## Configure the MCP client

```json
"mcpServers": {
  "supabird": {
    "url": "https://mcp.higress.ai/mcp-supabird/{generate_key}"
  }
}
```

Example prompts:

- "Show my connected social accounts."
- "Generate 10 post ideas in my style and save them as drafts."
- "Schedule this post for next Tuesday at 9am on X and LinkedIn."

SupaBird also has a native remote MCP server (OAuth) at `https://api.supabird.io/mcp`.

## Links

- Website: https://supabird.io
- API docs: https://api.supabird.io/v1/docs
- Privacy: https://supabird.io/privacy · Terms: https://supabird.io/terms
- Contact: farid@supabird.io
