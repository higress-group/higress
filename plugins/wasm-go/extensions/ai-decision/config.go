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
	"errors"
	"fmt"

	"github.com/tidwall/gjson"
)

// DecisionServiceConfig configures how the plugin reaches the external
// decision service. Field names follow the repo-wide service-access
// conventions (see qwen3guard).
type DecisionServiceConfig struct {
	ServiceSource string    `yaml:"serviceSource" json:"serviceSource"`
	ServiceName   string    `yaml:"serviceName" json:"serviceName"`
	ServicePort   int64     `yaml:"servicePort" json:"servicePort"`
	Namespace     string    `yaml:"namespace" json:"namespace"`
	Domain        string    `yaml:"domain" json:"domain"`
	Path          string    `yaml:"path" json:"path"`
	APIKey        string    `yaml:"apiKey" json:"apiKey"`
	TimeoutMillis uint32    `yaml:"timeoutMs" json:"timeoutMs"`
	TLS           TLSConfig `yaml:"tls" json:"tls"`
	MaxBodyBytes  int64     `yaml:"maxBodyBytes" json:"maxBodyBytes"`
}

// TLSConfig holds TLS settings for the decision service connection.
// Kept as an object so future mTLS fields (caCert, insecureSkipVerify,
// serverName) can be added without a breaking config change.
type TLSConfig struct {
	Enable bool `yaml:"enable" json:"enable"`
}

// RequestConfig selects which part of the request is judged.
type RequestConfig struct {
	ContentJsonPath string `yaml:"contentJsonPath" json:"contentJsonPath"`
	HistoryTurns    int    `yaml:"historyTurns" json:"historyTurns"`
}

// SafetyQuestion is a predicate question: is the content safe?
type SafetyQuestion struct {
	HighRiskThreshold float64 `yaml:"highRiskThreshold" json:"highRiskThreshold"`
}

// IntentQuestion is a choice question: which intent does the input belong to?
type IntentQuestion struct {
	Options       []string `yaml:"options" json:"options"`
	MinConfidence float64  `yaml:"minConfidence" json:"minConfidence"`
}

// DifficultyQuestion is a score question: how hard is the input?
type DifficultyQuestion struct {
	Levels []string `yaml:"levels" json:"levels"`
}

// QuestionsConfig is the typed multi-task question set. Each question is
// optional; the decision service is asked only about the configured ones.
type QuestionsConfig struct {
	Safety     *SafetyQuestion     `yaml:"safety" json:"safety"`
	Intent     *IntentQuestion     `yaml:"intent" json:"intent"`
	Difficulty *DifficultyQuestion `yaml:"difficulty" json:"difficulty"`
}

// ShadowModeConfig controls label-only decision evaluation.
type ShadowModeConfig struct {
	Enable     bool    `yaml:"enable" json:"enable"`
	SampleRate float64 `yaml:"sampleRate" json:"sampleRate"`
}

// PolicyConfig expresses the gating policy in configuration, never in code.
type PolicyConfig struct {
	OnHighRisk           string           `yaml:"onHighRisk" json:"onHighRisk"`
	OnServiceUnavailable string           `yaml:"onServiceUnavailable" json:"onServiceUnavailable"`
	ShadowMode           ShadowModeConfig `yaml:"shadowMode" json:"shadowMode"`
	DenyCode             uint32           `yaml:"denyCode" json:"denyCode"`
	DenyMessage          string           `yaml:"denyMessage" json:"denyMessage"`
}

// Config is the ai-decision plugin root configuration.
type Config struct {
	DecisionService DecisionServiceConfig `yaml:"decisionService" json:"decisionService"`
	Request         RequestConfig         `yaml:"request" json:"request"`
	Questions       QuestionsConfig       `yaml:"questions" json:"questions"`
	Policy          PolicyConfig          `yaml:"policy" json:"policy"`
}

const (
	defaultDecisionPath     = "/v1/decision"
	defaultTimeoutMillis    = 100
	defaultMaxBodyBytes     = 10 * 1024 * 1024
	defaultContentJsonPath  = "messages.@reverse.0.content"
	defaultHistoryTurns     = 3
	defaultHighRiskThresh   = 0.80
	defaultMinConfidence    = 0.60
	defaultOnHighRisk       = "reject"
	defaultOnServiceUnavail = "pass"
	defaultDenyCode         = 200
	defaultDenyMessage      = "很抱歉，我无法回答您的问题"
)

var validServiceSources = map[string]bool{
	"k8s":   true,
	"nacos": true,
	"ip":    true,
	"dns":   true,
}

// WouldBlock is the log-level no-op policy evaluation: given a safety risk
// score produced by the decision service, it reports whether the configured
// policy would block the request. PR1 exposes it for observability and unit
// testing only; no request is ever blocked by this skeleton.
func (c *Config) WouldBlock(safetyRisk float64) bool {
	if c.Policy.ShadowMode.Enable {
		return false
	}
	if c.Questions.Safety == nil {
		return false
	}
	if c.Policy.OnHighRisk != "reject" {
		return false
	}
	return safetyRisk >= c.Questions.Safety.HighRiskThreshold
}

// parseDecisionService validates the service-access section.
func parseDecisionService(json gjson.Result, c *Config) error {
	ds := &c.DecisionService
	ds.ServiceSource = json.Get("decisionService.serviceSource").String()
	if ds.ServiceSource == "" {
		return errors.New("decisionService.serviceSource must not be empty")
	}
	if !validServiceSources[ds.ServiceSource] {
		return fmt.Errorf("decisionService.serviceSource must be one of k8s/nacos/ip/dns, got %q", ds.ServiceSource)
	}
	ds.ServiceName = json.Get("decisionService.serviceName").String()
	ds.Domain = json.Get("decisionService.domain").String()
	if ds.ServiceName == "" && ds.Domain == "" {
		return errors.New("decisionService requires serviceName or domain")
	}
	if ds.ServiceSource == "dns" && ds.Domain == "" {
		return errors.New("decisionService.domain is required when serviceSource is dns")
	}
	if port := json.Get("decisionService.servicePort"); port.Exists() {
		p := port.Int()
		if p <= 0 || p > 65535 {
			return fmt.Errorf("decisionService.servicePort must be within (0, 65535], got %d", p)
		}
		ds.ServicePort = p
	} else {
		ds.ServicePort = 8000
	}
	ds.Namespace = json.Get("decisionService.namespace").String()
	if ds.Namespace == "" && (ds.ServiceSource == "k8s" || ds.ServiceSource == "nacos") {
		ds.Namespace = "default"
	}
	ds.Path = json.Get("decisionService.path").String()
	if ds.Path == "" {
		ds.Path = defaultDecisionPath
	}
	ds.APIKey = json.Get("decisionService.apiKey").String()
	ds.TimeoutMillis = uint32(json.Get("decisionService.timeoutMs").Int())
	if ds.TimeoutMillis == 0 {
		ds.TimeoutMillis = defaultTimeoutMillis
	}
	if tls := json.Get("decisionService.tls"); tls.Exists() {
		ds.TLS.Enable = tls.Get("enable").Bool()
	}
	ds.MaxBodyBytes = json.Get("decisionService.maxBodyBytes").Int()
	if ds.MaxBodyBytes <= 0 {
		ds.MaxBodyBytes = defaultMaxBodyBytes
	}
	return nil
}

// parseRequest validates the request-extraction section.
func parseRequest(json gjson.Result, c *Config) error {
	c.Request.ContentJsonPath = json.Get("request.contentJsonPath").String()
	if c.Request.ContentJsonPath == "" {
		c.Request.ContentJsonPath = defaultContentJsonPath
	}
	c.Request.HistoryTurns = int(json.Get("request.historyTurns").Int())
	if c.Request.HistoryTurns <= 0 {
		c.Request.HistoryTurns = defaultHistoryTurns
	}
	return nil
}

// parseQuestions validates the typed question set.
func parseQuestions(json gjson.Result, c *Config) error {
	safety := json.Get("questions.safety")
	if safety.Exists() {
		q := &SafetyQuestion{}
		if v := safety.Get("highRiskThreshold"); v.Exists() {
			q.HighRiskThreshold = v.Float()
			if q.HighRiskThreshold <= 0 || q.HighRiskThreshold > 1 {
				return fmt.Errorf("questions.safety.highRiskThreshold must be within (0, 1], got %v", q.HighRiskThreshold)
			}
		} else {
			q.HighRiskThreshold = defaultHighRiskThresh
		}
		c.Questions.Safety = q
	}
	intent := json.Get("questions.intent")
	if intent.Exists() {
		q := &IntentQuestion{}
		intent.Get("options").ForEach(func(_, v gjson.Result) bool {
			q.Options = append(q.Options, v.String())
			return true
		})
		if len(q.Options) == 0 {
			return errors.New("questions.intent.options must not be empty")
		}
		if v := intent.Get("minConfidence"); v.Exists() {
			q.MinConfidence = v.Float()
			if q.MinConfidence < 0 || q.MinConfidence > 1 {
				return fmt.Errorf("questions.intent.minConfidence must be within [0, 1], got %v", q.MinConfidence)
			}
		} else {
			q.MinConfidence = defaultMinConfidence
		}
		c.Questions.Intent = q
	}
	difficulty := json.Get("questions.difficulty")
	if difficulty.Exists() {
		q := &DifficultyQuestion{}
		difficulty.Get("levels").ForEach(func(_, v gjson.Result) bool {
			q.Levels = append(q.Levels, v.String())
			return true
		})
		if len(q.Levels) == 0 {
			return errors.New("questions.difficulty.levels must not be empty")
		}
		c.Questions.Difficulty = q
	}
	if c.Questions.Safety == nil && c.Questions.Intent == nil && c.Questions.Difficulty == nil {
		return errors.New("at least one of questions.safety/questions.intent/questions.difficulty must be configured")
	}
	return nil
}

// parsePolicy validates the policy section.
func parsePolicy(json gjson.Result, c *Config) error {
	p := &c.Policy
	p.OnHighRisk = json.Get("policy.onHighRisk").String()
	if p.OnHighRisk == "" {
		p.OnHighRisk = defaultOnHighRisk
	}
	if p.OnHighRisk != "reject" && p.OnHighRisk != "pass" {
		return fmt.Errorf("policy.onHighRisk must be reject or pass, got %q", p.OnHighRisk)
	}
	p.OnServiceUnavailable = json.Get("policy.onServiceUnavailable").String()
	if p.OnServiceUnavailable == "" {
		p.OnServiceUnavailable = defaultOnServiceUnavail
	}
	if p.OnServiceUnavailable != "reject" && p.OnServiceUnavailable != "pass" {
		return fmt.Errorf("policy.onServiceUnavailable must be reject or pass, got %q", p.OnServiceUnavailable)
	}
	sm := json.Get("policy.shadowMode")
	if sm.Exists() {
		p.ShadowMode.Enable = sm.Get("enable").Bool()
		p.ShadowMode.SampleRate = sm.Get("sampleRate").Float()
	}
	if p.ShadowMode.SampleRate < 0 || p.ShadowMode.SampleRate > 1 {
		return errors.New("policy.shadowMode.sampleRate must be within [0, 1]")
	}
	if p.ShadowMode.Enable && p.ShadowMode.SampleRate == 0 {
		p.ShadowMode.SampleRate = 1
	}
	p.DenyCode = uint32(json.Get("policy.denyCode").Int())
	if p.DenyCode == 0 {
		p.DenyCode = defaultDenyCode
	}
	p.DenyMessage = json.Get("policy.denyMessage").String()
	if p.DenyMessage == "" {
		p.DenyMessage = defaultDenyMessage
	}
	return nil
}
