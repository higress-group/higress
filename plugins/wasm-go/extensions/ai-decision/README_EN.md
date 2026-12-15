# ai-decision

> Status: skeleton PR (config parsing only, no decision calls yet). Proposal: [#5557](https://github.com/higress-group/higress/issues/5557).

AI gateway decision plugin: a single call to an external decision service returns typed scores (probabilities) for safety / intent / difficulty / session_type, gated by configuration-driven policies (thresholds, fail-open/closed, shadow mode).

## Configuration

```yaml
decisionService:
  serviceSource: dns          # k8s / nacos / ip / dns (required)
  serviceName: decision-svc   # at least one of serviceName/domain is required
  servicePort: 8000           # default 8000
  namespace: default
  domain: decision.internal   # required when serviceSource is dns
  path: /v1/decision          # default /v1/decision
  apiKey: ""
  timeoutMs: 100              # default 100
  tls:
    enable: true      # object form; mTLS fields (caCert etc.) added later
  maxBodyBytes: 10485760      # default 10MB
request:
  contentJsonPath: messages.@reverse.0.content   # default matches qwen3guard
  historyTurns: 3             # history turns for session_type detection
questions:
  safety:                     # predicate: is the content safe?
    highRiskThreshold: 0.80   # default 0.80
  intent:                     # choice: intent classification
    options: [billing, order, tech_support, other]
    minConfidence: 0.60       # below this, NotFound is emitted (default 0.60)
  difficulty:                 # score: difficulty levels
    levels: [easy, medium, hard]
policy:
  onHighRisk: reject          # reject / pass, default reject
  onServiceUnavailable: pass  # default pass (consistent with qwen3guard fail-open)
  shadowMode:
    enable: false             # off by default; label-only when enabled
    sampleRate: 0.0           # 1 when enable=true and unset
  denyCode: 200
  denyMessage: "Sorry, I cannot answer this question"
```

## Current version

Skeleton only: config parsing and validation are usable; the decision service call, question-granularity fallback aggregation, and policy enforcement follow in subsequent releases (see the Design in #5557).
