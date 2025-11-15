package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/thunderboltsid/mcp-nutanix/internal/client"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Subnet defines the Subnet tool
func SubnetList() mcp.Tool {
	return mcp.NewTool("subnet_list",
		mcp.WithDescription("List subnet resources"),
		mcp.WithString("filter",
			mcp.Description("Optional text filter (interpreted by LLM)"),
		),
	)
}

// SubnetListHandler implements the handler for the Subnet list tool
func SubnetListHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Get the Prism client
		prismClient := client.GetPrismClient()
		if prismClient == nil {
			return nil, fmt.Errorf("prism client not initialized, please set credentials first")
		}

		// Get v2 client and call networks endpoint
		v2Client := prismClient.V2()
		resp, err := v2Client.Get("networks/")
		if err != nil {
			return nil, fmt.Errorf("failed to get networks: %w", err)
		}
		defer resp.Body.Close()

		// Read response body
		bodyBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("failed to read response: %w", err)
		}

		// Check for HTTP errors
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("networks request failed with status %d: %s", resp.StatusCode, string(bodyBytes))
		}

		// Parse JSON response
		var networkResponse struct {
			Entities []struct {
				Name string `json:"name"`
				UUID string `json:"uuid"`
			} `json:"entities"`
		}

		if err := json.Unmarshal(bodyBytes, &networkResponse); err != nil {
			return nil, fmt.Errorf("failed to parse response: %w", err)
		}

		// Extract only name and uuid from entities
		result := make([]map[string]string, len(networkResponse.Entities))
		for i, entity := range networkResponse.Entities {
			result[i] = map[string]string{
				"name": entity.Name,
				"uuid": entity.UUID,
			}
		}

		// Convert to JSON
		jsonBytes, err := json.Marshal(result)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal result: %w", err)
		}

		return mcp.NewToolResultText(string(jsonBytes)), nil
	}
}

// SubnetCount defines the Subnet count tool
func SubnetCount() mcp.Tool {
	return mcp.NewTool("subnet_count",
		mcp.WithDescription("Count subnet resources"),
		mcp.WithString("filter",
			mcp.Description("Optional text filter (interpreted by LLM)"),
		),
	)
}

// SubnetCountHandler implements the handler for the Subnet count tool
func SubnetCountHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Get the Prism client
		prismClient := client.GetPrismClient()
		if prismClient == nil {
			return nil, fmt.Errorf("prism client not initialized, please set credentials first")
		}

		// Get v2 client and call networks endpoint
		v2Client := prismClient.V2()
		resp, err := v2Client.Get("networks/")
		if err != nil {
			return nil, fmt.Errorf("failed to get networks: %w", err)
		}
		defer resp.Body.Close()

		// Read response body
		bodyBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("failed to read response: %w", err)
		}

		// Check for HTTP errors
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("networks request failed with status %d: %s", resp.StatusCode, string(bodyBytes))
		}

		// Parse JSON response
		var networkResponse struct {
			Entities []struct {
				Name string `json:"name"`
				UUID string `json:"uuid"`
			} `json:"entities"`
			Metadata struct {
				TotalEntities int `json:"total_entities"`
			} `json:"metadata"`
		}

		if err := json.Unmarshal(bodyBytes, &networkResponse); err != nil {
			return nil, fmt.Errorf("failed to parse response: %w", err)
		}

		res := map[string]interface{}{
			"resource_type": "Subnet",
			"count":         len(networkResponse.Entities),
			"metadata":      networkResponse.Metadata,
		}

		// Convert to JSON
		jsonBytes, err := json.Marshal(res)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal result: %w", err)
		}

		return mcp.NewToolResultText(string(jsonBytes)), nil
	}
}
