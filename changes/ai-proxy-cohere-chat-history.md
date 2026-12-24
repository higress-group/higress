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

When converting OpenAI text conversations that end with a user turn to Cohere
v1, ai-proxy now sends the final question as `message`, leading system prompts
as `preamble`, and earlier turns in `chat_history`.

Fixes [#5599](https://github.com/higress-group/higress/issues/5599).
