---
title: AI 提示词模版
keywords: [ AI网关, AI提示词模版 ]
description: AI 提示词模版配置参考
---

## 功能说明

AI提示词模板，用于快速构建同类型的AI请求。

## 运行属性

插件执行阶段：`默认阶段`
插件执行优先级：`500`

## 配置说明
| 名称 | 数据类型 | 填写要求 | 默认值 | 描述 |
|----------------|-----------------|------|-----|----------------------------------|
| `templates` | array of object | 必填 | - | 模板设置 |

template object 配置说明：

| 名称 | 数据类型 | 填写要求 | 默认值 | 描述 |
|----------------|-----------------|------|-----|----------------------------------|
| `name` | string | 必填 | - | 模板名称 |
| `template.model` | string | 必填 | - | 模型名称 |
| `template.messages` | array of object | 必填 | - | 大模型输入 |

message object 配置说明：

| 名称 | 数据类型 | 填写要求 | 默认值 | 描述 |
|----------------|-----------------|------|-----|----------------------------------|
| `role` | string | 必填 | - | 角色 |
| `content` | string | 必填 | - | 消息 |

配置示例如下：

```yaml
templates:
- name: "developer-chat"
  template:
    model: gpt-3.5-turbo
    messages:
    - role: system
      content: "You are a {{program}} expert, in {{language}} programming language."
    - role: user
      content: "Write me a {{program}} program."
```

使用以上配置的请求body示例：

```json
{
  "template": "developer-chat",
  "properties": {
    "program": "quick sort",
    "language": "python"
  }
}
```

## 模板未找到

请求同时包含 `template` 和 `properties` 时，网关才会尝试展开模板。查不到模板名时，网关直接返回 HTTP 400，错误码为 `unknown_template`，请求不会发到上游。缺少 `properties` 时继续原样转发。显式的 `properties: null` 算字段存在。

`template-enable` 请求头的值恰好为 `false` 时跳过模板处理。缺少该头时默认启用。已配置的模板名仍按原规则展开。

可用计数器 `ai_prompt_template_unknown_template_total` 查看网关拒绝了多少次未知模板请求。如果部署了 `gw-error-format` 并配置了匹配规则，客户端看到的响应可能被它改写。
