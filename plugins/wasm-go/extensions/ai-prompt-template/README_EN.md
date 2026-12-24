---
title: AI Prompt Template
keywords: [ AI Gateway, AI Prompt Template ]
description: AI Prompt Template Configuration Reference
---
## Function Description
AI prompt templates are used to quickly build similar types of AI requests.

## Execution Properties
Plugin Execution Phase: `Default Phase`  
Plugin Execution Priority: `500`  

## Configuration Description
| Name            | Data Type         | Required | Default Value | Description                       |
|-----------------|-------------------|----------|---------------|-----------------------------------|
| `templates`     | array of object   | Required | -             | Template settings                 |

Template object configuration description:  
| Name                  | Data Type         | Required | Default Value | Description                       |
|-----------------------|-------------------|----------|---------------|-----------------------------------|
| `name`                | string            | Required | -             | Template name                     |
| `template.model`     | string            | Required | -             | Model name                        |
| `template.messages`   | array of object   | Required | -             | Input for large model            |

Message object configuration description:  
| Name           | Data Type         | Required | Default Value | Description                       |
|----------------|-------------------|----------|---------------|-----------------------------------|
| `role`         | string            | Required | -             | Role                              |
| `content`      | string            | Required | -             | Message                           |

Configuration example:  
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

Example request body using the above configuration:  
```json
{
  "template": "developer-chat",
  "properties": {
    "program": "quick sort",
    "language": "python"
  }
}
```  

## Template not found

The gateway expands a template when the request contains both `template` and `properties`. If the template name is missing from the gateway configuration, the gateway returns HTTP 400 with the error code `unknown_template` and does not send the request upstream. Requests without `properties` still pass through unchanged. An explicit `properties: null` counts as present.

Set the `template-enable` request header to exactly `false` to skip template processing. Processing is enabled by default when the header is absent. Configured template names continue to expand as before.

The `ai_prompt_template_unknown_template_total` counter tracks these rejections. If you deploy `gw-error-format` with a matching rule, it may rewrite the response the client sees.
