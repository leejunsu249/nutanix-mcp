package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/thunderboltsid/mcp-nutanix/internal/client"
	"github.com/thunderboltsid/mcp-nutanix/pkg/prompts"
	"github.com/thunderboltsid/mcp-nutanix/pkg/resources"
	"github.com/thunderboltsid/mcp-nutanix/pkg/tools"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// ToolRegistration holds a tool function and its handler
type ToolRegistration struct {
	Func    func() mcp.Tool
	Handler server.ToolHandlerFunc
}

// ResourceRegistration represents a resource and its associated tools
type ResourceRegistration struct {
	Tools           []ToolRegistration
	ResourceFunc    func() mcp.ResourceTemplate
	ResourceHandler server.ResourceTemplateHandlerFunc
}

// initializeFromEnvIfAvailable initializes the Prism client only if environment variables are available
func initializeFromEnvIfAvailable() {
	endpoint := os.Getenv("NUTANIX_ENDPOINT")
	username := os.Getenv("NUTANIX_USERNAME")
	password := os.Getenv("NUTANIX_PASSWORD")

	// Only initialize if all required environment variables are set
	// This allows prompt-based initialization to work when env vars are not present
	if endpoint != "" && username != "" && password != "" {
		client.Init(client.PrismClientProvider)
		fmt.Printf("Initialized Prism client from environment variables for endpoint: %s\n", endpoint)
	}
}

func main() {
	// Initialize the Prism client only if environment variables are available
	initializeFromEnvIfAvailable()

	// Define server hooks for logging and debugging
	hooks := &server.Hooks{}
	hooks.AddOnError(func(id any, method mcp.MCPMethod, message any, err error) {
		fmt.Printf("onError: %s, %v, %v, %v\n", method, id, message, err)
	})

	// Log level based on environment variable
	debugMode := os.Getenv("DEBUG") != ""
	if debugMode {
		hooks.AddBeforeAny(func(id any, method mcp.MCPMethod, message any) {
			fmt.Printf("beforeAny: %s, %v, %v\n", method, id, message)
		})
		hooks.AddOnSuccess(func(id any, method mcp.MCPMethod, message any, result any) {
			fmt.Printf("onSuccess: %s, %v, %v, %v\n", method, id, message, result)
		})
		hooks.AddBeforeInitialize(func(id any, message *mcp.InitializeRequest) {
			fmt.Printf("beforeInitialize: %v, %v\n", id, message)
		})
		hooks.AddAfterInitialize(func(id any, message *mcp.InitializeRequest, result *mcp.InitializeResult) {
			fmt.Printf("afterInitialize: %v, %v, %v\n", id, message, result)
		})
		hooks.AddAfterCallTool(func(id any, message *mcp.CallToolRequest, result *mcp.CallToolResult) {
			fmt.Printf("afterCallTool: %v, %v, %v\n", id, message, result)
		})
		hooks.AddBeforeCallTool(func(id any, message *mcp.CallToolRequest) {
			fmt.Printf("beforeCallTool: %v, %v\n", id, message)
		})
	}

	// Create a new MCP server
	s := server.NewMCPServer(
		"Prism Central",
		"0.0.1",
		server.WithResourceCapabilities(true, true),
		server.WithPromptCapabilities(true),
		server.WithLogging(),
		server.WithHooks(hooks),
	)

	// Add the prompts
	s.AddPrompt(prompts.SetCredentials(), prompts.SetCredentialsResponse())

	// Define all resources and tools
	resourceRegistrations := map[string]ResourceRegistration{
		"vm": {
			Tools: []ToolRegistration{
				{
					Func:    tools.VMList,
					Handler: tools.VMListHandler(),
				},
				{
					Func:    tools.VMCount,
					Handler: tools.VMCountHandler(),
				},
				{
					Func:    tools.VMCreate,
					Handler: tools.VMCreateHandler(),
				},
				{
					Func:    tools.VMPowerOn,
					Handler: tools.VMPowerOnHandler(),
				},
				{
					Func:    tools.VMIncreaseCpus,
					Handler: tools.VMIncreaseCpusHandler(),
				},
				{
					Func:    tools.VMIncreaseMemory,
					Handler: tools.VMIncreaseMemoryHandler(),
				},
			},
			ResourceFunc:    resources.VM,
			ResourceHandler: resources.VMHandler(),
		},
		"subnet": {
			Tools: []ToolRegistration{
				{
					Func:    tools.SubnetList,
					Handler: tools.SubnetListHandler(),
				},
				{
					Func:    tools.SubnetCount,
					Handler: tools.SubnetCountHandler(),
				},
			},
			ResourceFunc:    resources.Subnet,
			ResourceHandler: resources.SubnetHandler(),
		},
	}

	// Register all tools and resources
	for name, registration := range resourceRegistrations {
		// Add all tools
		for _, tool := range registration.Tools {
			s.AddTool(tool.Func(), tool.Handler)
			if debugMode {
				fmt.Printf("Registered %s resource and tool\n", name)
			}
		}

		// Add the resource
		s.AddResourceTemplate(registration.ResourceFunc(), registration.ResourceHandler)
	}

	// Determine server mode from environment variable
	// If SERVER_MODE is "sse" or SERVER_PORT is set, start SSE server
	// Otherwise, start stdio server (default)
	serverMode := os.Getenv("SERVER_MODE")
	port := os.Getenv("SERVER_PORT")
	
	if serverMode == "sse" || port != "" {
		// Start SSE server using MCP library (like kubernetes-mcp-server)
		if port == "" {
			port = "8080"
		}
		startSSEServer(s, port)
	} else {
		// Default: Start stdio server
		if err := server.ServeStdio(s); err != nil {
			fmt.Printf("Server error: %v\n", err)
			os.Exit(1)
		}
	}
}

// startSSEServer starts an SSE server using MCP library
// This implementation follows the mcp-go library pattern
func startSSEServer(s *server.MCPServer, port string) {
	// Create context function for request context (can be extended for auth headers)
	contextFunc := func(reqCtx context.Context, r *http.Request) context.Context {
		// Add any custom context values here (e.g., auth headers, request metadata)
		return reqCtx
	}

	// Build SSE server options
	options := []server.SSEOption{
		server.WithSSEContextFunc(contextFunc),
	}
	
	// Set BASE_URL if explicitly provided (useful for Kubernetes Service with ingress)
	if baseURL := os.Getenv("BASE_URL"); baseURL != "" {
		options = append(options, server.WithBaseURL(baseURL))
		log.Printf("Using BASE_URL: %s", baseURL)
	}

	// Create SSE server
	// The SSE server will handle:
	// - GET /sse: SSE endpoint that returns event: endpoint, data: /message?sessionId=xxx
	// - POST /message: MCP message endpoint
	sseServer := server.NewSSEServer(s, options...)
	if sseServer == nil {
		log.Fatalf("Failed to create SSE server")
	}

	// Get the handler from SSE server
	// The SSE server implements http.Handler interface
	var handler http.Handler = sseServer
	
	// Create HTTP server with the SSE handler
	httpServer := &http.Server{
		Addr:    ":" + port,
		Handler: handler,
	}

	log.Printf("SSE server created successfully")
	log.Printf("Starting HTTP server on %s", httpServer.Addr)
	log.Printf("SSE endpoint available at http://<host>:%s/sse", port)
	log.Printf("Message endpoint available at http://<host>:%s/message", port)
	
	// Start the HTTP server
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("SSE server error: %v", err)
	}
}

