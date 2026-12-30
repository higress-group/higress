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

# Preserve the current user question in Cohere chat requests

When converting OpenAI chat requests to Cohere v1, ai-proxy uses the last
non-empty user text as `message` and earlier user and assistant turns as
`chat_history`. System instructions move to `preamble` in their original order.
Requests with tool calls or tool results omit history because the text-only
converter cannot represent those turns. Requests without user text return HTTP 400.

Fixes [#5599](https://github.com/higress-group/higress/issues/5599).
