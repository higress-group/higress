# MCP Server
English | [简体中文](./README.md)

## Overview

MCP Server is a Golang Filter plugin based on Envoy that provides a unified MCP (Model Context Protocol) service interface. It supports integration with various backend services, including:

- Database Services: Supports multiple database access and management through GORM
- Configuration Service: Supports integration with Nacos configuration service
- Extensibility: Supports custom server implementations for easy integration with other services

> **Note**: MCP Server requires Higress version 2.1.0 or higher to be used.

## Database MCP endpoint authentication

The database login belongs in the `dsn`. Set a separate MCP username and password in Console. After upgrading, edit and save any existing database server that lacks these credentials. To retain its password on subsequent edits, keep the same username and leave the password blank. Changing the username requires a password.

For manual configuration, set the credentials for each database server in the `higress` field of the `higress-config` ConfigMap. Replace all placeholders and restrict read access to this ConfigMap.

```yaml
mcpServer:
  enable: true
  sse_path_suffix: /sse
  servers:
    - name: inventory
      type: database
      path: /mcp-servers/inventory
      domain_list: [mcp.example.com]
      config:
        dbType: mysql
        dsn: "<database DSN>"
        username: "<MCP username>"
        password: "<MCP password>"
```

Use HTTPS and send `Authorization: Basic <base64(MCP_USERNAME:MCP_PASSWORD)>` on POST requests and the SSE handshake. SSE also needs a matching session route and Redis. If consumer Key Auth is enabled, configure a separate header such as `X-API-Key` for the API key.

A server that fails to load returns 503 on its matching hosts and paths. Check the gateway's `mcp-server` logs and correct the configuration. A loaded server returns 401 for missing or incorrect Basic credentials. Upgrade the controller and gateway together to enable SSE checks and local 503 responses on Console database routes.

## MCP Server Development Guide

```go
// Register your server in the init function
// Parameter 1: Server name
// Parameter 2: Configuration struct instance
func init() {
	common.GlobalRegistry.RegisterServer("demo", &DemoConfig{})
}

// Server configuration struct
type DemoConfig struct {
	helloworld string
}

// Parse configuration method
// Parse and validate configuration items from the config map
func (c *DBConfig) ParseConfig(config map[string]any) error {
	helloworld, ok := config["helloworld"].(string)
	if !ok { return errors.New("missing helloworld")}
	c.helloworld = helloworld
	return nil
}

// Create a new MCP server instance
// serverName: Server name
// Returns: MCP server instance and possible error
func (c *DBConfig) NewServer(serverName string) (*common.MCPServer, error) {
	mcpServer := common.NewMCPServer(serverName, Version)
    
	// Add tool methods to the server
	// mcpServer.AddTool()	
	
	// Add resources to the server
	// mcpServer.AddResource()
	
	return mcpServer, nil
}
```

**Note**: 
You need to use underscore imports in config.go to execute the package's init function
```go
import (
	_ "github.com/alibaba/higress/plugins/golang-filter/mcp-server/servers/gorm"
)
```