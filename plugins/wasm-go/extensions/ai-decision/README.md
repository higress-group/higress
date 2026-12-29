# ai-decision

> 状态：骨架 PR（仅配置解析，无决策调用）。提案见 [#5557](https://github.com/higress-group/higress/issues/5557)。

AI 网关决策插件：单次调用外部决策服务，同时获取 safety / intent / difficulty / session_type 的类型化分数（概率），按配置化策略（阈值、fail-open/closed、shadow mode）执行门控。

## 配置说明

```yaml
decisionService:
  serviceSource: dns          # k8s / nacos / ip / dns（必填）
  serviceName: decision-svc   # 与 domain 至少配置一个
  servicePort: 8000           # 默认 8000
  namespace: default
  domain: decision.internal   # serviceSource 为 dns 时必填
  path: /v1/decision          # 默认 /v1/decision
  apiKey: ""
  timeoutMs: 100              # 默认 100
  tls:
    enable: true      # object form; mTLS fields (caCert etc.) added later
  maxBodyBytes: 10485760      # 默认 10MB
request:
  contentJsonPath: messages.@reverse.0.content   # 默认与 qwen3guard 一致
  historyTurns: 3             # session_type 判定所需历史轮次
questions:
  safety:                     # predicate：是否安全
    highRiskThreshold: 0.80   # 默认 0.80
  intent:                     # choice：意图多分类
    options: [billing, order, tech_support, other]
    minConfidence: 0.60       # 低于此置信度写 NotFound（默认 0.60）
  difficulty:                 # score：难度分档
    levels: [easy, medium, hard]
policy:
  onHighRisk: reject          # reject / pass，默认 reject
  onServiceUnavailable: pass  # 默认 pass（与 qwen3guard fail-open 一致）
  shadowMode:
    enable: false             # 默认关闭；开启只打标不生效
    sampleRate: 0.0           # enable=true 且未配置时取 1
  denyCode: 200
  denyMessage: "很抱歉，我无法回答您的问题"
```

## 当前版本说明

本版本为骨架：配置解析与校验已可用，决策服务调用、问题粒度降级聚合、策略执行、拒答形态将在后续版本实现（见 #5557 的 Design）。
