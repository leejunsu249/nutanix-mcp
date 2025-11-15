package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/thunderboltsid/mcp-nutanix/internal/client"
	"github.com/thunderboltsid/mcp-nutanix/pkg/resources"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"k8s.io/klog"
)

// VM defines the VM tool
func VMList() mcp.Tool {
	return mcp.NewTool("vm_list",
		mcp.WithDescription("List vm resources"),
		mcp.WithString("filter",
			mcp.Description("Optional text filter (interpreted by LLM)"),
		),
	)
}

// VMListHandler implements the handler for the VM list tool
func VMListHandler() server.ToolHandlerFunc {
	return CreateListToolHandler(
		resources.ResourceTypeVM,
		// Define the ListResourceFunc implementation
		func(ctx context.Context, client *client.NutanixClient, filter string) (interface{}, error) {
			klog.Infof("[VMList] Starting VM list request (filter: %s)", filter)

			// Use ListAll function to get all resources
			resp, err := client.V3().ListAllVM(ctx, "")
			if err != nil {
				klog.Errorf("[VMList] Error: %v", err)
				return nil, err
			}

			klog.Infof("[VMList] Success: found %d VMs", len(resp.Entities))
			return resp, nil
		},
	)
}

// VMCount defines the VM count tool
func VMCount() mcp.Tool {
	return mcp.NewTool("vm_count",
		mcp.WithDescription("Count vm resources"),
		mcp.WithString("filter",
			mcp.Description("Optional text filter (interpreted by LLM)"),
		),
	)
}

// VMCountHandler implements the handler for the VM count tool
func VMCountHandler() server.ToolHandlerFunc {
	return CreateCountToolHandler(
		resources.ResourceTypeVM,
		// Define the ListResourceFunc implementation
		func(ctx context.Context, client *client.NutanixClient, filter string) (interface{}, error) {
			klog.Infof("[VMCount] Starting VM count request (filter: %s)", filter)

			// Use ListAll function to get all resources
			resp, err := client.V3().ListAllVM(ctx, "")

			if err != nil {
				klog.Errorf("[VMCount] Error: %v", err)
				return nil, err
			}

			res := map[string]interface{}{
				"resource_type": "VM",
				"count":         len(resp.Entities),
				"metadata":      resp.Metadata,
			}

			klog.Infof("[VMCount] Success: count=%d", len(resp.Entities))
			return res, nil
		},
	)
}

// VMCreate defines the VM create tool
func VMCreate() mcp.Tool {
	return mcp.NewTool("vm_create",
		mcp.WithDescription("Create a new VM from a VM template"),
		mcp.WithString("vm_uuid",
			mcp.Description("UUID of the source VM template to create from (optional, uses NUTANIX_TEMPLATE_UUID env var if not provided)"),
		),
		mcp.WithString("name",
			mcp.Description("Name of the VM to create"),
		),
		mcp.WithNumber("num_vcpus",
			mcp.Description("Number of vCPUs (optional)"),
		),
		mcp.WithNumber("memory_mb",
			mcp.Description("Memory in MB (optional)"),
		),
		mcp.WithString("network_uuid",
			mcp.Description("UUID of the subnet for network configuration (optional)"),
		),
		mcp.WithString("container_uuid",
			mcp.Description("UUID of the storage container (optional)"),
		),
	)
}

// VMCreateHandler implements the handler for the VM create tool
func VMCreateHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		klog.Info("[VMCreate] Starting VM create request")
		
		// Get the Prism client
		prismClient := client.GetPrismClient()
		if prismClient == nil {
			klog.Error("[VMCreate] Error: prism client not initialized")
			return nil, fmt.Errorf("prism client not initialized, please set credentials first")
		}

		// Extract vm_uuid from parameter or environment variable
		vmUUID, ok := request.Params.Arguments["vm_uuid"].(string)
		if !ok || vmUUID == "" {
			// Try to get from environment variable
			vmUUID = os.Getenv("NUTANIX_TEMPLATE_UUID")
			if vmUUID == "" {
				klog.Error("[VMCreate] Error: vm_uuid parameter or NUTANIX_TEMPLATE_UUID environment variable is required")
				return nil, fmt.Errorf("vm_uuid parameter or NUTANIX_TEMPLATE_UUID environment variable is required")
			}
		}

		name, ok := request.Params.Arguments["name"].(string)
		if !ok || name == "" {
			klog.Error("[VMCreate] Error: name parameter is required")
			return nil, fmt.Errorf("name parameter is required")
		}

		klog.Infof("[VMCreate] Creating VM: name=%s, template_uuid=%s", name, vmUUID)

		// Build clone request body
		cloneRequest := map[string]interface{}{
			"spec_list": []map[string]interface{}{
				{
					"name": name,
				},
			},
		}

		// Add optional num_vcpus
		if vcpus, ok := request.Params.Arguments["num_vcpus"].(float64); ok {
			cloneRequest["spec_list"].([]map[string]interface{})[0]["num_vcpus"] = int64(vcpus)
			cloneRequest["spec_list"].([]map[string]interface{})[0]["num_cores_per_vcpu"] = int64(1)
		}

		// Add optional memory_mb
		if memoryMB, ok := request.Params.Arguments["memory_mb"].(float64); ok {
			cloneRequest["spec_list"].([]map[string]interface{})[0]["memory_mb"] = int64(memoryMB)
		}

		// Add optional network configuration
		if networkUUID, ok := request.Params.Arguments["network_uuid"].(string); ok && networkUUID != "" {
			vmNics := []map[string]interface{}{
				{
					"network_uuid": networkUUID,
				},
			}
			cloneRequest["spec_list"].([]map[string]interface{})[0]["vm_nics"] = vmNics
			cloneRequest["spec_list"].([]map[string]interface{})[0]["override_network_config"] = true
		}

		// Get v2 client and perform clone request
		v2Client := prismClient.V2()
		clonePath := fmt.Sprintf("vms/%s/clone", vmUUID)
		
		// Log request details
		requestJSON, _ := json.Marshal(cloneRequest)
		klog.Infof("[VMCreate] Request: POST %s, body=%s", clonePath, string(requestJSON))
		
		resp, err := v2Client.Post(clonePath, cloneRequest)
		if err != nil {
			klog.Errorf("[VMCreate] Error: failed to clone VM: %v", err)
			return nil, fmt.Errorf("failed to clone VM: %w", err)
		}
		defer resp.Body.Close()

		// Read response body
		bodyBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			klog.Errorf("[VMCreate] Error: failed to read response: %v", err)
			return nil, fmt.Errorf("failed to read response: %w", err)
		}

		// Check for HTTP errors
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			klog.Errorf("[VMCreate] Error: clone request failed with status %d: %s", resp.StatusCode, string(bodyBytes))
			return nil, fmt.Errorf("clone request failed with status %d: %s", resp.StatusCode, string(bodyBytes))
		}

		klog.Infof("[VMCreate] Success: status=%d, response=%s", resp.StatusCode, string(bodyBytes))
		return mcp.NewToolResultText(string(bodyBytes)), nil
	}
}

// VMPowerOn defines the VM power on tool
func VMPowerOn() mcp.Tool {
	return mcp.NewTool("vm_power_state_on",
		mcp.WithDescription("Power on a VM by setting power_state to POWERING_ON"),
		mcp.WithString("vm_uuid",
			mcp.Description("UUID of the VM to power on"),
		),
	)
}

// VMPowerOnHandler implements the handler for the VM power on tool
func VMPowerOnHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		klog.Info("[VMPowerOn] Starting VM power on request")

		// Get the Prism client
		prismClient := client.GetPrismClient()
		if prismClient == nil {
			klog.Error("[VMPowerOn] Error: prism client not initialized")
			return nil, fmt.Errorf("prism client not initialized, please set credentials first")
		}

		// Extract vm_uuid from parameter
		vmUUID, ok := request.Params.Arguments["vm_uuid"].(string)
		if !ok || vmUUID == "" {
			klog.Error("[VMPowerOn] Error: vm_uuid parameter is required")
			return nil, fmt.Errorf("vm_uuid parameter is required")
		}

		klog.Infof("[VMPowerOn] Powering on VM: uuid=%s", vmUUID)

		// Build power state update request body
		updateRequest := map[string]interface{}{
			"transition": "ON",
		}

		// Get v2 client and perform POST request
		v2Client := prismClient.V2()
		updatePath := fmt.Sprintf("vms/%s/set_power_state", vmUUID)

		// Log request details
		requestJSON, _ := json.Marshal(updateRequest)
		klog.Infof("[VMPowerOn] Request: POST %s, body=%s", updatePath, string(requestJSON))

		resp, err := v2Client.Post(updatePath, updateRequest)
		if err != nil {
			klog.Errorf("[VMPowerOn] Error: failed to power on VM: %v", err)
			return nil, fmt.Errorf("failed to power on VM: %w", err)
		}
		defer resp.Body.Close()

		// Read response body
		bodyBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			klog.Errorf("[VMPowerOn] Error: failed to read response: %v", err)
			return nil, fmt.Errorf("failed to read response: %w", err)
		}

		// Check for HTTP errors
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			klog.Errorf("[VMPowerOn] Error: power on request failed with status %d: %s", resp.StatusCode, string(bodyBytes))
			return nil, fmt.Errorf("power on request failed with status %d: %s", resp.StatusCode, string(bodyBytes))
		}

		klog.Infof("[VMPowerOn] Success: status=%d, response=%s", resp.StatusCode, string(bodyBytes))
		return mcp.NewToolResultText(string(bodyBytes)), nil
	}
}

// VMIncreaseCpus defines the VM CPU increase tool
func VMIncreaseCpus() mcp.Tool {
	return mcp.NewTool("vm_increase_cpus",
		mcp.WithDescription("Increase the number of vCPUs for a VM"),
		mcp.WithString("vm_uuid",
			mcp.Description("UUID of the VM to increase CPUs"),
		),
		mcp.WithNumber("num_vcpus",
			mcp.Description("New number of vCPUs (must be greater than current)"),
		),
	)
}

// VMIncreaseCpusHandler implements the handler for the VM CPU increase tool
func VMIncreaseCpusHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		klog.Info("[VMIncreaseCpus] Starting VM CPU increase request")

		// Get the Prism client
		prismClient := client.GetPrismClient()
		if prismClient == nil {
			klog.Error("[VMIncreaseCpus] Error: prism client not initialized")
			return nil, fmt.Errorf("prism client not initialized, please set credentials first")
		}

		// Extract vm_uuid from parameter
		vmUUID, ok := request.Params.Arguments["vm_uuid"].(string)
		if !ok || vmUUID == "" {
			klog.Error("[VMIncreaseCpus] Error: vm_uuid parameter is required")
			return nil, fmt.Errorf("vm_uuid parameter is required")
		}

		// Extract num_vcpus from parameter
		numVcpus, ok := request.Params.Arguments["num_vcpus"].(float64)
		if !ok || numVcpus <= 0 {
			klog.Error("[VMIncreaseCpus] Error: num_vcpus parameter is required and must be greater than 0")
			return nil, fmt.Errorf("num_vcpus parameter is required and must be greater than 0")
		}

		klog.Infof("[VMIncreaseCpus] Increasing VM CPUs: uuid=%s, num_vcpus=%d", vmUUID, int64(numVcpus))

		// Build CPU increase request body
		updateRequest := map[string]interface{}{
			"num_vcpus":         int64(numVcpus),
			"num_cores_per_vcpu": int64(1),
		}

		// Get v2 client and perform PUT request
		v2Client := prismClient.V2()
		updatePath := fmt.Sprintf("vms/%s", vmUUID)

		// Log request details
		requestJSON, _ := json.Marshal(updateRequest)
		klog.Infof("[VMIncreaseCpus] Request: PUT %s, body=%s", updatePath, string(requestJSON))

		resp, err := v2Client.Put(updatePath, updateRequest)
		if err != nil {
			klog.Errorf("[VMIncreaseCpus] Error: failed to increase VM CPUs: %v", err)
			return nil, fmt.Errorf("failed to increase VM CPUs: %w", err)
		}
		defer resp.Body.Close()

		// Read response body
		bodyBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			klog.Errorf("[VMIncreaseCpus] Error: failed to read response: %v", err)
			return nil, fmt.Errorf("failed to read response: %w", err)
		}

		// Check for HTTP errors
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			klog.Errorf("[VMIncreaseCpus] Error: CPU increase request failed with status %d: %s", resp.StatusCode, string(bodyBytes))
			return nil, fmt.Errorf("CPU increase request failed with status %d: %s", resp.StatusCode, string(bodyBytes))
		}

		klog.Infof("[VMIncreaseCpus] Success: status=%d, response=%s", resp.StatusCode, string(bodyBytes))
		return mcp.NewToolResultText(string(bodyBytes)), nil
	}
}

// VMIncreaseMemory defines the VM memory increase tool
func VMIncreaseMemory() mcp.Tool {
	return mcp.NewTool("vm_increase_memory",
		mcp.WithDescription("Increase the memory (in MB) for a VM"),
		mcp.WithString("vm_uuid",
			mcp.Description("UUID of the VM to increase memory"),
		),
		mcp.WithNumber("memory_mb",
			mcp.Description("New memory in MB (must be greater than current)"),
		),
	)
}

// VMIncreaseMemoryHandler implements the handler for the VM memory increase tool
func VMIncreaseMemoryHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		klog.Info("[VMIncreaseMemory] Starting VM memory increase request")

		// Get the Prism client
		prismClient := client.GetPrismClient()
		if prismClient == nil {
			klog.Error("[VMIncreaseMemory] Error: prism client not initialized")
			return nil, fmt.Errorf("prism client not initialized, please set credentials first")
		}

		// Extract vm_uuid from parameter
		vmUUID, ok := request.Params.Arguments["vm_uuid"].(string)
		if !ok || vmUUID == "" {
			klog.Error("[VMIncreaseMemory] Error: vm_uuid parameter is required")
			return nil, fmt.Errorf("vm_uuid parameter is required")
		}

		// Extract memory_mb from parameter
		memoryMB, ok := request.Params.Arguments["memory_mb"].(float64)
		if !ok || memoryMB <= 0 {
			klog.Error("[VMIncreaseMemory] Error: memory_mb parameter is required and must be greater than 0")
			return nil, fmt.Errorf("memory_mb parameter is required and must be greater than 0")
		}

		klog.Infof("[VMIncreaseMemory] Increasing VM memory: uuid=%s, memory_mb=%d", vmUUID, int64(memoryMB))

		// Build memory increase request body
		updateRequest := map[string]interface{}{
			"memory_mb": int64(memoryMB),
		}

		// Get v2 client and perform PUT request
		v2Client := prismClient.V2()
		updatePath := fmt.Sprintf("vms/%s", vmUUID)

		// Log request details
		requestJSON, _ := json.Marshal(updateRequest)
		klog.Infof("[VMIncreaseMemory] Request: PUT %s, body=%s", updatePath, string(requestJSON))

		resp, err := v2Client.Put(updatePath, updateRequest)
		if err != nil {
			klog.Errorf("[VMIncreaseMemory] Error: failed to increase VM memory: %v", err)
			return nil, fmt.Errorf("failed to increase VM memory: %w", err)
		}
		defer resp.Body.Close()

		// Read response body
		bodyBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			klog.Errorf("[VMIncreaseMemory] Error: failed to read response: %v", err)
			return nil, fmt.Errorf("failed to read response: %w", err)
		}

		// Check for HTTP errors
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			klog.Errorf("[VMIncreaseMemory] Error: memory increase request failed with status %d: %s", resp.StatusCode, string(bodyBytes))
			return nil, fmt.Errorf("memory increase request failed with status %d: %s", resp.StatusCode, string(bodyBytes))
		}

		klog.Infof("[VMIncreaseMemory] Success: status=%d, response=%s", resp.StatusCode, string(bodyBytes))
		return mcp.NewToolResultText(string(bodyBytes)), nil
	}
}
