// Copyright (c) 2022 Alibaba Group Holding Ltd.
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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/log"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/santhosh-tekuri/jsonschema"
	"github.com/tidwall/gjson"
)

const (
	defaultHeaderSchema = "header"
	defaultBodySchema   = "body"
	defaultRejectedCode = 403
)

func main() {}

func decodeJSON(body []byte) (interface{}, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var document interface{}
	if err := decoder.Decode(&document); err != nil {
		return nil, err
	}
	var trailing interface{}
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("multiple JSON values in request body")
		}
		return nil, err
	}
	return normalizeJSONNumbers(document)
}

func normalizeJSONNumbers(value interface{}) (interface{}, error) {
	switch typed := value.(type) {
	case json.Number:
		return normalizeJSONNumber(typed)
	case []interface{}:
		for i, item := range typed {
			normalized, err := normalizeJSONNumbers(item)
			if err != nil {
				return nil, err
			}
			typed[i] = normalized
		}
	case map[string]interface{}:
		for key, item := range typed {
			normalized, err := normalizeJSONNumbers(item)
			if err != nil {
				return nil, err
			}
			typed[key] = normalized
		}
	}
	return value, nil
}

func normalizeJSONNumber(number json.Number) (json.Number, error) {
	literal := number.String()
	// Overflowing literals are rejected; underflow to zero is accepted, matching
	// the float64 semantics of the previous decoding path.
	value, err := strconv.ParseFloat(literal, 64)
	if errors.Is(err, strconv.ErrRange) {
		if value == 0 {
			return json.Number("0"), nil
		}
		return "", fmt.Errorf("JSON number overflows float64")
	}
	if err != nil {
		return "", fmt.Errorf("invalid JSON number")
	}
	if value == 0 && acceptsDecimalUnderflow(literal) {
		return json.Number(strconv.FormatFloat(value, 'g', -1, 64)), nil
	}
	rational, ok := new(big.Rat).SetString(literal)
	if !ok {
		return "", fmt.Errorf("invalid JSON number")
	}
	if rational.IsInt() {
		return json.Number(rational.Num().String()), nil
	}
	// Numeric literals are normalized to their float64 value when the exact literal
	// cannot be represented as an integer or finite decimal within float64 semantics;
	// this matches the previous decoding path's semantics.
	if _, exact := rational.Float64(); !exact && math.Abs(value) < 0x1p-1022 {
		return json.Number(strconv.FormatFloat(value, 'g', -1, 64)), nil
	}
	return number, nil
}

// acceptsDecimalUnderflow recognizes a conservative subset of JSON decimals.
// Go 1.24.4 math/big/ratconv.go accepts a nonzero decimal mantissa with
// no fractional digits when the absolute exponent is at most 1e6.
// Call only after ParseFloat succeeds and rounds the literal to zero.
func acceptsDecimalUnderflow(literal string) bool {
	coefficient, exponent, found := strings.Cut(strings.ToLower(literal), "e-")
	if !found {
		return false
	}
	coefficient = strings.TrimPrefix(coefficient, "-")
	if len(coefficient) == 0 || len(coefficient) > 19 || coefficient[0] < '1' || coefficient[0] > '9' {
		return false
	}
	for _, digit := range coefficient {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	if len(exponent) == 0 {
		return false
	}
	for _, digit := range exponent {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	parsed, err := strconv.ParseUint(exponent, 10, 64)
	return err == nil && parsed <= 1_000_000
}

func validateJSONDocument(schema *jsonschema.Schema, document interface{}) (err error) {
	// Defense against upstream library panics: report them as validation failures rather than crashing.
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("JSON schema validation panic: %v", recovered)
		}
	}()
	return schema.ValidateInterface(document)
}

func init() {
	wrapper.SetCtx(
		"request-validation",
		wrapper.ProcessRequestHeadersBy(onHttpRequestHeaders),
		wrapper.ProcessRequestBodyBy(onHttpRequestBody),
		wrapper.ParseConfigBy(parseConfig),
	)
}

// Config is the config for request validation.
type Config struct {
	// compiler is the compiler for json schema.
	compiler *jsonschema.Compiler
	// rejectedCode is the code for rejected request.
	rejectedCode uint32
	// rejectedMsg is the message for rejected request.
	rejectedMsg string
	// draft is the draft version of json schema.
	draft *jsonschema.Draft
	// enableBodySchema is the flag for enable body schema.
	enableBodySchema bool
	// enableHeaderSchema is the flag for enable header schema.
	enableHeaderSchema bool
}

func parseConfig(result gjson.Result, config *Config, log log.Log) error {
	headerSchema := result.Get("header_schema").String()
	bodySchema := result.Get("body_schema").String()
	enableSwagger := result.Get("enable_swagger").Bool()
	enableOas3 := result.Get("enable_oas3").Bool()
	code := result.Get("rejected_code").Int()
	msg := result.Get("rejected_msg").String()

	// set config default value
	config.enableBodySchema = false
	config.enableHeaderSchema = false

	// check enable_swagger and enable_oas3
	if enableSwagger && enableOas3 {
		return fmt.Errorf("enable_swagger and enable_oas3 can not be true at the same time")
	}

	// set draft version
	if enableSwagger {
		config.draft = jsonschema.Draft4
	}
	if enableOas3 {
		config.draft = jsonschema.Draft7
	}
	if !enableSwagger && !enableOas3 {
		config.draft = jsonschema.Draft7
	}

	// create compiler
	compiler := jsonschema.NewCompiler()
	compiler.Draft = config.draft
	config.compiler = compiler

	// add header schema to compiler
	if headerSchema != "" {
		err := config.compiler.AddResource(defaultHeaderSchema, strings.NewReader(headerSchema))
		if err != nil {
			return err
		}
		config.enableHeaderSchema = true
	}

	// add body schema to compiler
	if bodySchema != "" {
		err := config.compiler.AddResource(defaultBodySchema, strings.NewReader(bodySchema))
		if err != nil {
			return err
		}
		config.enableBodySchema = true
	}

	// check rejected_code is valid
	if code != 0 && code > 100 && code < 600 {
		config.rejectedCode = uint32(code)
	} else {
		config.rejectedCode = defaultRejectedCode
	}
	config.rejectedMsg = msg

	return nil
}

func onHttpRequestHeaders(ctx wrapper.HttpContext, config Config, log log.Log) types.Action {
	if !config.enableBodySchema {
		ctx.DontReadRequestBody()
	}
	if !config.enableHeaderSchema {
		return types.ActionContinue
	}

	// get headers
	headers, err := proxywasm.GetHttpRequestHeaders()
	if err != nil {
		log.Errorf("get request headers failed: %v", err)
		return types.ActionContinue
	}

	// covert to schema
	schema := make(map[string]interface{})
	for _, header := range headers {
		schema[header[0]] = header[1]
	}

	// convert to json string
	schemaBytes, err := json.Marshal(schema)
	if err != nil {
		log.Errorf("marshal schema failed: %v", err)
		return types.ActionContinue
	}

	// validate
	document := strings.NewReader(string(schemaBytes))
	compile, err := config.compiler.Compile(defaultHeaderSchema)
	if err != nil {
		log.Errorf("compile schema failed: %v", err)
		return types.ActionContinue
	}
	err = compile.Validate(document)
	if err != nil {
		log.Errorf("validate request headers failed: %v", err)
		proxywasm.SendHttpResponseWithDetail(config.rejectedCode, "request-validation.invalid_headers", nil, []byte(config.rejectedMsg), -1)
		return types.ActionPause
	}

	return types.ActionContinue
}

func onHttpRequestBody(ctx wrapper.HttpContext, config Config, body []byte, log log.Log) types.Action {
	if !config.enableBodySchema {
		return types.ActionContinue
	}

	compile, err := config.compiler.Compile(defaultBodySchema)
	if err != nil {
		log.Errorf("compile schema failed: %v", err)
		return types.ActionContinue
	}
	document, err := decodeJSON(body)
	if err == nil {
		err = validateJSONDocument(compile, document)
	}
	if err != nil {
		log.Errorf("validate request body failed: %v", err)
		proxywasm.SendHttpResponseWithDetail(config.rejectedCode, "request-validation.invalid_body", nil, []byte(config.rejectedMsg), -1)
		return types.ActionPause
	}

	return types.ActionContinue
}
