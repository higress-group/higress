# ai-context-limit log troubleshooting

[中文](ai-context-limit-faq.md)

## Where to find token estimates and limit rejections

Starting with plugin version 1.0.2, a text request emits one stage log at info level. The `encode_done` entry shows the token estimate, limit, and timings. A rejected request also emits `blocked:`. Use `grep -F '[aicl]'` for stage logs and `grep -F 'blocked:'` for rejection logs, which have a separate prefix. The default warning level suppresses these stage logs.

## How to confirm that a multimodal request bypassed the limit

When a multimodal request passes through, the plugin emits no stage logs at info level. Temporarily set `--component-log-level wasm:debug` in Envoy or `global.proxy.componentLogLevel="wasm:debug"` in the Higress Helm configuration. This exposes `body_received`, `extract_done`, and the multimodal bypass message. The setting enables debug logs for all Wasm plugins. Restore the previous level after troubleshooting. This change reduces log output at info level. The messages are still formatted.

## Where to look when encoder initialization fails

On initialization failure, the plugin writes `[ai-context-limit] init encoder failed:` to stdout. Gateway v2.2.5 captures it as a Wasm info log. Temporarily enable info to see it during startup. At the default warning level, send a text request through the plugin and look for the `[aicl] token encoder not initialized` error in the gateway logs.
