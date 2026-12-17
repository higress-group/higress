package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/tidwall/gjson"
)

func TestJsonToGrayConfig(t *testing.T) {
	allConfigData := `{"grayKey":"userid","rules":[{"name":"inner-user","grayKeyValue":["00000001","00000005"]},{"name":"beta-user","grayKeyValue":["00000002","00000003"],"grayTagKey":"level","grayTagValue":["level3","level5"]}],"deploy":{"base":{"version":"base"},"gray":[{"name":"beta-user","version":"gray","enabled":true}]}}`
	var tests = []struct {
		testName string
		grayKey  string
		json     string
	}{
		{"完整的数据", "userid", allConfigData},
	}
	for _, test := range tests {
		testName := test.testName
		t.Run(testName, func(t *testing.T) {
			var grayConfig = &GrayConfig{}
			JsonToGrayConfig(gjson.Parse(test.json), grayConfig)
			assert.Equal(t, test.grayKey, grayConfig.GrayKey)
		})
	}
}

// TestJsonToGrayConfigStoreMaxAge 覆盖 storeMaxAge 配置的解析：
// 该字段曾因 err 判断写反（仅 err != nil 时赋值）且读取了错误的
// PascalCase key，导致用户配置被静默忽略，非法的 StoreMaxAge 反而
// 把 Max-Age 置为 0，使灰度版本 Cookie 立即过期。
func TestJsonToGrayConfigStoreMaxAge(t *testing.T) {
	const defaultStoreMaxAge = 60 * 60 * 24 * 365

	t.Run("custom storeMaxAge is applied", func(t *testing.T) {
		grayConfig := &GrayConfig{}
		err := JsonToGrayConfig(gjson.Parse(`{"grayKey":"userid","storeMaxAge":3600}`), grayConfig)
		assert.NoError(t, err)
		assert.Equal(t, 3600, grayConfig.StoreMaxAge)
	})

	t.Run("default storeMaxAge is used when absent", func(t *testing.T) {
		grayConfig := &GrayConfig{}
		err := JsonToGrayConfig(gjson.Parse(`{"grayKey":"userid"}`), grayConfig)
		assert.NoError(t, err)
		assert.Equal(t, defaultStoreMaxAge, grayConfig.StoreMaxAge)
	})

	t.Run("invalid storeMaxAge falls back to default", func(t *testing.T) {
		grayConfig := &GrayConfig{}
		err := JsonToGrayConfig(gjson.Parse(`{"grayKey":"userid","storeMaxAge":"not-a-number"}`), grayConfig)
		assert.NoError(t, err)
		assert.Equal(t, defaultStoreMaxAge, grayConfig.StoreMaxAge)
	})
}

// TestJsonToGrayConfigRuleValidation 覆盖灰度部署与灰度规则名字一致性的校验：
// 启用且未配置 weight 的 grayDeployments 必须能匹配到同名 rules，否则配置解析
// 直接返回错误，让问题在插件启动时暴露，而不是等到每个 HTML 请求再 panic。
func TestJsonToGrayConfigRuleValidation(t *testing.T) {
	t.Run("enabled deployment without matching rule returns error", func(t *testing.T) {
		json := `{"grayKey":"userid","rules":[{"name":"inner-user","grayKeyValue":["00000001"]}],"baseDeployment":{"version":"base"},"grayDeployments":[{"name":"beta-user","version":"gray","enabled":true}]}`
		grayConfig := &GrayConfig{}
		err := JsonToGrayConfig(gjson.Parse(json), grayConfig)
		assert.ErrorContains(t, err, "beta-user")
	})

	t.Run("enabled deployment with rules omitted returns error", func(t *testing.T) {
		json := `{"grayKey":"userid","baseDeployment":{"version":"base"},"grayDeployments":[{"name":"beta-user","version":"gray","enabled":true}]}`
		grayConfig := &GrayConfig{}
		err := JsonToGrayConfig(gjson.Parse(json), grayConfig)
		assert.ErrorContains(t, err, "beta-user")
	})

	t.Run("weighted deployment does not require a matching rule", func(t *testing.T) {
		json := `{"grayKey":"userid","rules":[{"name":"inner-user","grayKeyValue":["00000001"]}],"baseDeployment":{"version":"base"},"grayDeployments":[{"name":"beta-user","version":"gray","enabled":true,"weight":80}]}`
		grayConfig := &GrayConfig{}
		err := JsonToGrayConfig(gjson.Parse(json), grayConfig)
		assert.NoError(t, err)
		assert.Equal(t, 80, grayConfig.GrayWeight)
	})

	t.Run("weighted-only deployment without rules is accepted", func(t *testing.T) {
		json := `{"grayKey":"userid","baseDeployment":{"version":"base"},"grayDeployments":[{"name":"weighted","version":"gray","enabled":true,"weight":80}]}`
		grayConfig := &GrayConfig{}
		err := JsonToGrayConfig(gjson.Parse(json), grayConfig)
		assert.NoError(t, err)
		assert.Equal(t, 80, grayConfig.GrayWeight)
		assert.Len(t, grayConfig.GrayDeployments, 1)
	})

	t.Run("mixed order without rules is accepted", func(t *testing.T) {
		json := `{"grayKey":"userid","baseDeployment":{"version":"base"},"grayDeployments":[{"name":"legacy","version":"gray","enabled":true},{"name":"weighted","version":"gray","enabled":true,"weight":80}]}`
		grayConfig := &GrayConfig{}
		err := JsonToGrayConfig(gjson.Parse(json), grayConfig)
		assert.NoError(t, err)
		assert.Equal(t, 80, grayConfig.GrayWeight)
		assert.Len(t, grayConfig.GrayDeployments, 2)
		assert.Equal(t, "legacy", grayConfig.GrayDeployments[0].Name)
		assert.Equal(t, "weighted", grayConfig.GrayDeployments[1].Name)
	})

	t.Run("enabled deployment with matching rule passes validation", func(t *testing.T) {
		json := `{"grayKey":"userid","rules":[{"name":"inner-user","grayKeyValue":["00000001"]}],"baseDeployment":{"version":"base"},"grayDeployments":[{"name":"inner-user","version":"gray","enabled":true}]}`
		grayConfig := &GrayConfig{}
		err := JsonToGrayConfig(gjson.Parse(json), grayConfig)
		assert.NoError(t, err)
		assert.Len(t, grayConfig.GrayDeployments, 1)
	})

	t.Run("disabled deployment without matching rule is ignored", func(t *testing.T) {
		json := `{"grayKey":"userid","rules":[{"name":"inner-user","grayKeyValue":["00000001"]}],"baseDeployment":{"version":"base"},"grayDeployments":[{"name":"beta-user","version":"gray","enabled":false}]}`
		grayConfig := &GrayConfig{}
		err := JsonToGrayConfig(gjson.Parse(json), grayConfig)
		assert.NoError(t, err)
		assert.Empty(t, grayConfig.GrayDeployments)
	})
}

// TestJsonToGrayConfigWeightedDeploymentKeepsParsing 确认带 weight 的部署仍然会被
// 正常解析并写入 GrayWeight，避免新增的规则校验误伤比例灰度配置。
func TestJsonToGrayConfigWeightedDeploymentKeepsParsing(t *testing.T) {
	json := `{"grayKey":"userid","rules":[{"name":"inner-user","grayKeyValue":["00000001"]}],"baseDeployment":{"version":"base","backendVersion":"base-backend"},"grayDeployments":[{"name":"beta-user","version":"gray","enabled":true,"weight":80,"backendVersion":"gray-backend"}]}`
	grayConfig := &GrayConfig{}
	err := JsonToGrayConfig(gjson.Parse(json), grayConfig)
	assert.NoError(t, err)
	assert.Equal(t, 80, grayConfig.GrayWeight)
	assert.Len(t, grayConfig.GrayDeployments, 1)
	assert.Equal(t, "beta-user", grayConfig.GrayDeployments[0].Name)
	assert.Equal(t, "gray-backend", grayConfig.GrayDeployments[0].BackendVersion)
	assert.Equal(t, "base-backend", grayConfig.BaseDeployment.BackendVersion)
}
