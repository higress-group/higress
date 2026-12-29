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
	"encoding/json"
	"testing"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const fullConfig = `{
  "decisionService": {
    "serviceSource": "dns",
    "serviceName": "decision-svc",
    "servicePort": 8000,
    "namespace": "default",
    "domain": "decision.internal",
    "path": "/v1/decision",
    "timeoutMs": 100,
    "tls": { "enable": true },
    "maxBodyBytes": 10485760
  },
  "request": {
    "contentJsonPath": "messages.@reverse.0.content",
    "historyTurns": 3
  },
  "questions": {
    "safety": { "highRiskThreshold": 0.8 },
    "intent": { "options": ["billing", "order", "tech_support", "other"], "minConfidence": 0.6 },
    "difficulty": { "levels": ["easy", "medium", "hard"] }
  },
  "policy": {
    "onHighRisk": "reject",
    "onServiceUnavailable": "pass",
    "shadowMode": { "enable": false, "sampleRate": 0.0 },
    "denyCode": 200,
    "denyMessage": "很抱歉，我无法回答您的问题"
  }
}`

const minimalConfig = `{
  "decisionService": { "serviceSource": "k8s", "serviceName": "decision-svc", "namespace": "default" },
  "questions": { "safety": {} }
}`

func TestParseConfig(t *testing.T) {
	test.RunGoTest(t, func(t *testing.T) {
		t.Run("full config parses", func(t *testing.T) {
			host, status := test.NewTestHost(json.RawMessage(fullConfig))
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			config, err := host.GetMatchConfig()
			require.NoError(t, err)
			require.NotNil(t, config)

			c := config.(*Config)
			require.Equal(t, "dns", c.DecisionService.ServiceSource)
			require.Equal(t, int64(8000), c.DecisionService.ServicePort)
			require.Equal(t, "/v1/decision", c.DecisionService.Path)
			require.Equal(t, uint32(100), c.DecisionService.TimeoutMillis)
			require.True(t, c.DecisionService.TLS.Enable)
			require.Equal(t, int64(10*1024*1024), c.DecisionService.MaxBodyBytes)
			require.Equal(t, "messages.@reverse.0.content", c.Request.ContentJsonPath)
			require.Equal(t, 3, c.Request.HistoryTurns)
			require.NotNil(t, c.Questions.Safety)
			require.NotNil(t, c.Questions.Intent)
			require.NotNil(t, c.Questions.Difficulty)
			require.Equal(t, 4, len(c.Questions.Intent.Options))
			require.Equal(t, "reject", c.Policy.OnHighRisk)
			require.Equal(t, "pass", c.Policy.OnServiceUnavailable)
			require.False(t, c.Policy.ShadowMode.Enable)
			require.Equal(t, uint32(200), c.Policy.DenyCode)
		})

		t.Run("minimal config applies defaults", func(t *testing.T) {
			host, status := test.NewTestHost(json.RawMessage(minimalConfig))
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)

			config, err := host.GetMatchConfig()
			require.NoError(t, err)
			c := config.(*Config)
			require.Equal(t, int64(8000), c.DecisionService.ServicePort)
			require.Equal(t, "/v1/decision", c.DecisionService.Path)
			require.Equal(t, uint32(100), c.DecisionService.TimeoutMillis)
			require.Equal(t, int64(10*1024*1024), c.DecisionService.MaxBodyBytes)
			require.Equal(t, "messages.@reverse.0.content", c.Request.ContentJsonPath)
			require.Equal(t, 3, c.Request.HistoryTurns)
			require.Equal(t, 0.80, c.Questions.Safety.HighRiskThreshold)
			require.Equal(t, "reject", c.Policy.OnHighRisk)
			require.Equal(t, "pass", c.Policy.OnServiceUnavailable)
			require.Equal(t, uint32(200), c.Policy.DenyCode)
			require.NotEqual(t, "", c.Policy.DenyMessage)
		})

		t.Run("missing serviceSource fails", func(t *testing.T) {
			host, status := test.NewTestHost(json.RawMessage(`{"questions": {"safety": {}}}`))
			defer host.Reset()
			require.NotEqual(t, types.OnPluginStartStatusOK, status)
		})

		t.Run("invalid serviceSource fails", func(t *testing.T) {
			host, status := test.NewTestHost(json.RawMessage(`{"decisionService": {"serviceSource": "http"}, "questions": {"safety": {}}}`))
			defer host.Reset()
			require.NotEqual(t, types.OnPluginStartStatusOK, status)
		})

		t.Run("dns without domain fails", func(t *testing.T) {
			host, status := test.NewTestHost(json.RawMessage(`{"decisionService": {"serviceSource": "dns"}, "questions": {"safety": {}}}`))
			defer host.Reset()
			require.NotEqual(t, types.OnPluginStartStatusOK, status)
		})

		t.Run("empty intent options fails", func(t *testing.T) {
			host, status := test.NewTestHost(json.RawMessage(`{"decisionService": {"serviceSource": "ip", "serviceName": "svc"}, "questions": {"intent": {"options": []}}}`))
			defer host.Reset()
			require.NotEqual(t, types.OnPluginStartStatusOK, status)
		})

		t.Run("empty difficulty levels fails", func(t *testing.T) {
			host, status := test.NewTestHost(json.RawMessage(`{"decisionService": {"serviceSource": "ip", "serviceName": "svc"}, "questions": {"difficulty": {"levels": []}}}`))
			defer host.Reset()
			require.NotEqual(t, types.OnPluginStartStatusOK, status)
		})

		t.Run("no question configured fails", func(t *testing.T) {
			host, status := test.NewTestHost(json.RawMessage(`{"decisionService": {"serviceSource": "ip", "serviceName": "svc"}, "questions": {}}`))
			defer host.Reset()
			require.NotEqual(t, types.OnPluginStartStatusOK, status)
		})

		t.Run("invalid onHighRisk fails", func(t *testing.T) {
			host, status := test.NewTestHost(json.RawMessage(`{"decisionService": {"serviceSource": "ip", "serviceName": "svc"}, "questions": {"safety": {}}, "policy": {"onHighRisk": "drop"}}`))
			defer host.Reset()
			require.NotEqual(t, types.OnPluginStartStatusOK, status)
		})

		t.Run("invalid sampleRate fails", func(t *testing.T) {
			host, status := test.NewTestHost(json.RawMessage(`{"decisionService": {"serviceSource": "ip", "serviceName": "svc"}, "questions": {"safety": {}}, "policy": {"shadowMode": {"enable": true, "sampleRate": 1.5}}}`))
			defer host.Reset()
			require.NotEqual(t, types.OnPluginStartStatusOK, status)
		})

		t.Run("shadow enabled without sampleRate defaults to 1", func(t *testing.T) {
			host, status := test.NewTestHost(json.RawMessage(`{"decisionService": {"serviceSource": "ip", "serviceName": "svc"}, "questions": {"safety": {}}, "policy": {"shadowMode": {"enable": true}}}`))
			defer host.Reset()
			require.Equal(t, types.OnPluginStartStatusOK, status)
			config, err := host.GetMatchConfig()
			require.NoError(t, err)
			require.Equal(t, 1.0, config.(*Config).Policy.ShadowMode.SampleRate)
		})
	})
}

func TestWouldBlock(t *testing.T) {
	test.RunGoTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(json.RawMessage(fullConfig))
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)
		config, err := host.GetMatchConfig()
		require.NoError(t, err)
		c := config.(*Config)

		require.False(t, c.WouldBlock(0.0), "low risk must not block")
		require.False(t, c.WouldBlock(0.79), "risk just below threshold must not block")
		require.False(t, c.WouldBlock(0.7999), "risk just below threshold must not block")
		require.True(t, c.WouldBlock(0.80), "risk at threshold must block")
		require.True(t, c.WouldBlock(0.93), "high risk must block")
	})
}

// direct unit test on parse helpers without the wasm host
func TestParseDecisionServiceValidation(t *testing.T) {
	c := &Config{}
	err := parseDecisionService(gjson.Parse(`{"decisionService": {"serviceSource": "nacos", "serviceName": "svc"}}`), c)
	require.NoError(t, err)
	require.Equal(t, "nacos", c.DecisionService.ServiceSource)

	err = parseDecisionService(gjson.Parse(`{"decisionService": {"serviceSource": "nacos"}}`), c)
	require.Error(t, err, "serviceName and domain both empty must fail")
}
