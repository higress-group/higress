// Copyright (c) 2025 Alibaba Group Holding Ltd.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/log"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/tidwall/gjson"
)

func main() {}

func init() {
	wrapper.SetCtx(
		"ai-decision",
		wrapper.ParseConfigBy(parseConfig),
		wrapper.ProcessRequestHeadersBy(onHttpRequestHeaders),
		wrapper.ProcessRequestBodyBy(onHttpRequestBody),
	)
}

func parseConfig(json gjson.Result, c *Config, log log.Log) error {
	if err := parseDecisionService(json, c); err != nil {
		return err
	}
	if err := parseRequest(json, c); err != nil {
		return err
	}
	if err := parseQuestions(json, c); err != nil {
		return err
	}
	return parsePolicy(json, c)
}

func onHttpRequestHeaders(ctx wrapper.HttpContext, config Config, log log.Log) types.Action {
	// Skeleton PR: no decision call is made here. Header-level handling
	// (stripping client-injected decision headers) arrives with the policy
	// enforcement PR.
	return types.HeaderStopIteration
}

func onHttpRequestBody(ctx wrapper.HttpContext, config Config, body []byte, log log.Log) types.Action {
	// Skeleton PR: log-level no-op decision client. The actual decision
	// service call, question-granularity fallback aggregation, and policy
	// enforcement follow in subsequent PRs.
	log.Debugf("ai-decision skeleton: request body of %d bytes received; decision call not yet implemented", len(body))
	return types.ActionContinue
}
