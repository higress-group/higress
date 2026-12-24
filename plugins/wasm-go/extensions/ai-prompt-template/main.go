package main

import (
	"fmt"
	"strings"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/log"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/tidwall/gjson"
)

const (
	unknownTemplateDetail = "ai-prompt-template.unknown_template"
	unknownTemplateBody   = `{"error":{"message":"The gateway could not find the requested prompt template.","type":"invalid_request_error","code":"unknown_template"}}`
	unknownTemplateMetric = "ai_prompt_template_unknown_template_total"
)

func main() {}

func init() {
	wrapper.SetCtx(
		"ai-prompt-template",
		wrapper.ParseConfigBy(parseConfig),
		wrapper.ProcessRequestHeadersBy(onHttpRequestHeaders),
		wrapper.ProcessRequestBodyBy(onHttpRequestBody),
	)
}

type AIPromptTemplateConfig struct {
	templates       map[string]string
	unknownTemplate proxywasm.MetricCounter
}

func parseConfig(json gjson.Result, config *AIPromptTemplateConfig, log log.Log) error {
	config.templates = make(map[string]string)
	config.unknownTemplate = proxywasm.DefineCounterMetric(unknownTemplateMetric)
	for _, v := range json.Get("templates").Array() {
		config.templates[v.Get("name").String()] = v.Get("template").Raw
		log.Info(v.Get("template").Raw)
	}
	return nil
}

func onHttpRequestHeaders(ctx wrapper.HttpContext, config AIPromptTemplateConfig, log log.Log) types.Action {
	ctx.DisableReroute()
	templateEnable, _ := proxywasm.GetHttpRequestHeader("template-enable")
	if templateEnable == "false" {
		ctx.DontReadRequestBody()
		return types.ActionContinue
	}
	proxywasm.RemoveHttpRequestHeader("content-length")
	return types.ActionContinue
}

func onHttpRequestBody(ctx wrapper.HttpContext, config AIPromptTemplateConfig, body []byte, log log.Log) types.Action {
	requested := gjson.GetBytes(body, "template")
	if !requested.Exists() {
		return types.ActionContinue
	}
	properties := gjson.GetBytes(body, "properties")
	if !properties.Exists() {
		return types.ActionContinue
	}

	name := requested.String()
	template, found := config.templates[name]
	if !found {
		config.unknownTemplate.Increment(1)
		log.Warnf("unknown prompt template %q", name)
		headers := [][2]string{{"content-type", "application/json"}}
		if err := proxywasm.SendHttpResponseWithDetail(400, unknownTemplateDetail, headers, []byte(unknownTemplateBody), -1); err != nil {
			log.Errorf("send unknown template response: %v", err)
		}
		return types.ActionPause
	}

	for key, value := range properties.Map() {
		template = strings.ReplaceAll(template, fmt.Sprintf("{{%s}}", key), value.String())
	}
	proxywasm.ReplaceHttpRequestBody([]byte(template))
	return types.ActionContinue
}
