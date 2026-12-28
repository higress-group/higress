module github.com/alibaba/higress/plugins/wasm-go/extensions/ai-load-balancer

go 1.24.1

toolchain go1.24.3

require (
	github.com/higress-group/proxy-wasm-go-sdk v0.0.0-20251103120604-77e9cce339d2
	github.com/higress-group/wasm-go v1.2.1
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/prometheus/client_model v0.6.2
	github.com/tidwall/gjson v1.18.0
	github.com/tidwall/resp v0.1.1
	go.uber.org/multierr v1.11.0
)

require (
	github.com/google/uuid v1.6.0 // indirect
	github.com/prometheus/common v0.64.0
	github.com/tidwall/match v1.1.1 // indirect
	github.com/tidwall/pretty v1.2.1 // indirect
	google.golang.org/protobuf v1.36.6 // indirect
)

require (
	github.com/alibaba/higress/plugins/wasm-go/pkg/jsonbody v0.0.0
	github.com/tidwall/sjson v1.2.5 // indirect
)

require (
	github.com/alicebob/miniredis/v2 v2.41.0
	github.com/stretchr/testify v1.10.0
	github.com/yuin/gopher-lua v1.1.1
)

require (
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/kr/pretty v0.3.1 // indirect
	github.com/pmezard/go-difflib v1.0.0 // indirect
	github.com/tetratelabs/wazero v1.7.2 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace github.com/alibaba/higress/plugins/wasm-go/pkg/jsonbody => ../../pkg/jsonbody
