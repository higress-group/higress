package main

import (
	"errors"
	"fmt"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/log"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/tidwall/gjson"
)

func main() {}

func init() {
	wrapper.SetCtx(
		"gw-error-format",
		wrapper.ParseConfigBy(parseConfig),
		wrapper.ProcessResponseHeadersBy(onHttpResponseHeader),
		wrapper.ProcessResponseBodyBy(onHttpResponseBody),
	)
}

type MyConfig struct {
	rules      []gjson.Result
	set_header []gjson.Result
}

func parseConfig(json gjson.Result, config *MyConfig, log log.Log) error {
	config.set_header = json.Get("set_header").Array()
	config.rules = json.Get("rules").Array()
	for _, item := range config.rules {
		log.Info("config.rules: " + item.String())
		if item.Get("match.statuscode").String() == "" {
			return errors.New("missing match.statuscode in config")
		}
		if item.Get("replace.statuscode").String() == "" {
			return errors.New("missing replace.statuscode in config")
		}
	}

	return nil
}

const (
	// matchedRuleIndexKey stores the index of the rule that matched in onHttpResponseHeader,
	// so that onHttpResponseBody can verify the body match before rewriting status and headers.
	matchedRuleIndexKey = "gw-error-format:matched-rule-index"
)

func onHttpResponseHeader(ctx wrapper.HttpContext, config MyConfig, log log.Log) types.Action {
	dontReadResponseBody := false
	currentStatuscode, _ := proxywasm.GetHttpResponseHeader(":status")

	for i, item := range config.rules {
		configMatchStatuscode := item.Get("match.statuscode").String()
		switch currentStatuscode {
		case configMatchStatuscode:
			_, err := proxywasm.GetHttpResponseHeader("x-envoy-upstream-service-time")
			if err != nil {
				// Status code matches and no upstream service time header.
				// We need to also match the response body before rewriting status/headers.
				// Store the matched rule index and defer the rewrite to onHttpResponseBody.
				configMatchResponsebody := item.Get("match.responsebody").String()
				if configMatchResponsebody == "" {
					// No response body match configured; safe to rewrite now.
					applyResponseHeaders(config, i, log)
				} else {
					// Body match required; defer to onHttpResponseBody.
					ctx.SetContext(matchedRuleIndexKey, i)
				}
				return types.ActionContinue
			} else {
				dontReadResponseBody = true
				break
			}
		default:
			dontReadResponseBody = true
		}
	}

	if dontReadResponseBody {
		ctx.DontReadResponseBody()
	}
	return types.ActionContinue
}

func applyResponseHeaders(config MyConfig, ruleIndex int, log log.Log) {
	item := config.rules[ruleIndex]
	configReplaceStatuscode := item.Get("replace.statuscode").String()

	proxywasm.RemoveHttpResponseHeader("content-length")
	proxywasm.ReplaceHttpResponseHeader(":status", configReplaceStatuscode)
	for _, item_header := range config.set_header {
		item_header.ForEach(func(key, value gjson.Result) bool {
			err := proxywasm.ReplaceHttpResponseHeader(key.String(), value.String())
			if err != nil {
				log.Critical(fmt.Sprintf("failed ReplaceHttpResponseHeader %s", item_header.String()))
			}
			return true
		})
	}
}

func onHttpResponseBody(ctx wrapper.HttpContext, config MyConfig, body []byte, log log.Log) types.Action {
	bodyStr := string(body)

	// Check if a rule was matched in onHttpResponseHeader (deferred status/header rewrite).
	if matchedIndex, ok := ctx.GetContext(matchedRuleIndexKey).(int); ok {
		item := config.rules[matchedIndex]
		configMatchResponsebody := item.Get("match.responsebody").String()
		configReplaceResponsebody := item.Get("replace.responsebody").String()

		if bodyStr == configMatchResponsebody {
			// Body matches: apply the deferred status/header rewrite and replace body.
			applyResponseHeaders(config, matchedIndex, log)
			proxywasm.ReplaceHttpResponseBody([]byte(configReplaceResponsebody))
		}
		// If body does not match, do nothing — original status/headers/body are preserved.
		return types.ActionContinue
	}

	// Legacy path: rules without match.responsebody already had headers applied in onHttpResponseHeader.
	for _, item := range config.rules {
		configMatchResponsebody := item.Get("match.responsebody").String()
		configReplaceResponsebody := item.Get("replace.responsebody").String()
		if configMatchResponsebody != "" && bodyStr == configMatchResponsebody {
			proxywasm.ReplaceHttpResponseBody([]byte(configReplaceResponsebody))
			return types.ActionContinue
		}
	}

	return types.ActionContinue
}