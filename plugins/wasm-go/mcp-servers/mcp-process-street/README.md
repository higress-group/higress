# Process Street MCP Server

An MCP server configuration for the [Process Street Public API](https://public-api.process.st/api/v1.1). Process Street is an agentic process automation platform for running workflows, tasks, approvals, forms, pages and data sets.

Process Street also runs its own hosted MCP server: [https://www.process.st/help/docs/mcp-server/](https://www.process.st/help/docs/mcp-server/)

## Features

- List, create and update workflows, workflow revisions, tasks and logic rules
- Start, assign, update and archive workflow runs
- Read and update form field values, comments, attachments and approvals
- Manage pages, files, folders, forms and data sets, including records and saved views
- Manage scheduled workflows and incoming webhooks
- 215 tools generated from the official OpenAPI specification

## Usage Guide

### Get an API key

In Process Street, open your organization settings and create an API key. Each key carries the permissions of the user who created it. Requests send it in the `X-API-Key` header.

### Generate SSE URL

On the MCP Server interface, log in and enter the API key to generate the URL.

### Configure MCP Client

On the user's MCP Client interface, add the generated SSE URL to the MCP Server list.

```json
"mcpServers": {
    "process-street": {
      "url": "https://mcp.higress.ai/mcp-process-street/{generate_key}"
    }
}
```
