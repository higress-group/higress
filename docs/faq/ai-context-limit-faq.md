# ai-context-limit 日志排查

[English](ai-context-limit-faq-en.md)

## 怎么查 token 估算和超限

从插件 1.0.2 开始，info 下的文本请求有一条 `encode_done` 阶段日志，可以看估算 token 数、阈值和耗时。超限时还会有一条 `blocked:`。用 `grep -F '[aicl]'` 筛阶段日志，超限日志没有这个前缀，要用 `grep -F 'blocked:'` 单独筛。默认 warning 下不会输出这些阶段日志。

## 怎么确认多模态请求走了旁路

多模态请求放行时，info 下没有阶段日志。可以临时在 Envoy 启动参数中设置 `--component-log-level wasm:debug`，或者在 Higress Helm 配置中设置 `global.proxy.componentLogLevel="wasm:debug"`。打开后可以看到 `body_received`、`extract_done` 和多模态放行提示。这个设置会打开所有 Wasm 插件的 debug 日志，排查结束后记得恢复。这次调整减少的是 info 下的日志输出，日志格式化仍会执行。

## 编码器初始化失败去哪儿看

插件初始化失败时会向 stdout 写出 `[ai-context-limit] init encoder failed:`。Gateway v2.2.5 会将这条信息记为 Wasm info 日志，排查启动问题时可临时开启 info。默认 warning 下，可以发一个会经过该插件的文本请求，在网关日志中查找 `[aicl] token encoder not initialized` 的 error 日志。
