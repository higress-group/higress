<!--
Copyright 2026 alibaba

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
-->

# Keep database MCP requests off the HTTP upstream

Higress returns HTTP 503 for requests to a built-in MCP server that fails to
load. Console-managed database routes also return 503 when the MCP filter is
disabled. This keeps HTTP requests away from the database port.

Upgrade the controller and gateway together. For existing database servers
that lack endpoint credentials, set a separate MCP username and password in
Console and save the server. Clients must send HTTP Basic credentials on
both POST requests and SSE handshakes.
