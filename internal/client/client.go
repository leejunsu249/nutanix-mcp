package client

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/nutanix-cloud-native/prism-go-client/environment"
	"github.com/nutanix-cloud-native/prism-go-client/environment/providers/local"
	"github.com/nutanix-cloud-native/prism-go-client/environment/providers/mcp"
	envtypes "github.com/nutanix-cloud-native/prism-go-client/environment/types"
	prismclientv3 "github.com/nutanix-cloud-native/prism-go-client/v3"
	prismclientv4 "github.com/nutanix-cloud-native/prism-go-client/v4"
	"k8s.io/klog"
)

var (
	prismClient *NutanixClient
)

func Init(modelcontextclient mcp.ModelContextClient) {
	prismClient = &NutanixClient{
		env:           environment.NewEnvironment(local.NewProvider(), mcp.NewProvider(modelcontextclient)),
		v3ClientCache: prismclientv3.NewClientCache(),
		v4ClientCache: prismclientv4.NewClientCache(),
	}
}

func GetPrismClient() *NutanixClient {
	if prismClient == nil {
		panic("Prism client not initialized. Call Init() first.")
	}

	return prismClient
}

type NutanixClient struct {
	env           envtypes.Environment
	v3ClientCache *prismclientv3.ClientCache
	v4ClientCache *prismclientv4.ClientCache
	v2Client      *V2Client
	v2ClientOnce  sync.Once
}

// GetV3Client returns the v3 client
func (n *NutanixClient) V3() prismclientv3.Service {
	c, err := n.v3ClientCache.GetOrCreate(n)
	if err != nil {
		panic(err)
	}

	return c.V3
}

// GetV4Client returns the v4 client
func (n *NutanixClient) V4() *prismclientv4.Client {
	c, err := n.v4ClientCache.GetOrCreate(n)
	if err != nil {
		panic(err)
	}

	return c
}

// V2 returns the v2.0 API client
func (n *NutanixClient) V2() *V2Client {
	n.v2ClientOnce.Do(func() {
		n.v2Client = NewV2Client(n)
	})
	return n.v2Client
}

// Key returns the constant client name
// This implements the CachedClientParams interface of prism-go-client
func (n *NutanixClient) Key() string {
	return "mcp-server"
}

// ManagementEndpoint returns the management endpoint of the Nutanix cluster
// This implements the CachedClientParams interface of prism-go-client
func (n *NutanixClient) ManagementEndpoint() envtypes.ManagementEndpoint {
	mgmtEndpoint, err := n.env.GetManagementEndpoint(envtypes.Topology{})
	if err != nil {
		klog.Errorf("failed to get management endpoint: %s", err.Error())
		return envtypes.ManagementEndpoint{}
	}

	return *mgmtEndpoint
}

// V2Client is a client for Nutanix Prism Gateway v2.0 API
type V2Client struct {
	baseURL    string
	httpClient *http.Client
	username   string
	password   string
}

// NewV2Client creates a new v2.0 API client
func NewV2Client(n *NutanixClient) *V2Client {
	// Get endpoint from environment or model context
	endpoint := os.Getenv("NUTANIX_ENDPOINT")
	username := os.Getenv("NUTANIX_USERNAME")
	password := os.Getenv("NUTANIX_PASSWORD")

	// Try to get from model context if not in environment
	if endpoint == "" {
		if val, err := PrismClientProvider.GetValue("endpoint"); err == nil {
			endpoint = val
		}
	}
	if username == "" {
		if val, err := PrismClientProvider.GetValue("username"); err == nil {
			username = val
		}
	}
	if password == "" {
		if val, err := PrismClientProvider.GetValue("password"); err == nil {
			password = val
		}
	}

	// Extract IP address from endpoint (remove https:// and port if present)
	ipAddr := endpoint
	if strings.HasPrefix(ipAddr, "https://") {
		ipAddr = strings.TrimPrefix(ipAddr, "https://")
	}
	if strings.HasPrefix(ipAddr, "http://") {
		ipAddr = strings.TrimPrefix(ipAddr, "http://")
	}
	// Remove port if present
	if idx := strings.Index(ipAddr, ":"); idx != -1 {
		ipAddr = ipAddr[:idx]
	}

	// Build v2.0 base URL: https://%s:9440//PrismGateway/services/rest/v2.0/
	baseURL := fmt.Sprintf("https://%s:9440//PrismGateway/services/rest/v2.0/", ipAddr)

	// Check insecure flag
	insecure := os.Getenv("NUTANIX_INSECURE") == "true"
	if !insecure {
		if val, err := PrismClientProvider.GetValue("insecure"); err == nil {
			insecure = val == "true"
		}
	}

	// Create HTTP client with TLS config
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: insecure,
		},
	}

	httpClient := &http.Client{
		Transport: tr,
	}

	return &V2Client{
		baseURL:    baseURL,
		httpClient: httpClient,
		username:   username,
		password:   password,
	}
}

// GetBaseURL returns the base URL for v2.0 API
func (v *V2Client) GetBaseURL() string {
	return v.baseURL
}

// GetHTTPClient returns the HTTP client with authentication
func (v *V2Client) GetHTTPClient() *http.Client {
	return v.httpClient
}

// GetUsername returns the username
func (v *V2Client) GetUsername() string {
	return v.username
}

// GetPassword returns the password
func (v *V2Client) GetPassword() string {
	return v.password
}

// DoRequest performs an HTTP request with Basic Auth
func (v *V2Client) DoRequest(method, path string, body interface{}) (*http.Response, error) {
	url := v.baseURL + strings.TrimPrefix(path, "/")
	
	var reqBody io.Reader
	if body != nil {
		jsonData, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		reqBody = bytes.NewBuffer(jsonData)
	}

	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set Basic Auth
	req.SetBasicAuth(v.username, v.password)

	// Set headers
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", "application/json")

	// Perform request
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}

	return resp, nil
}

// Get performs a GET request
func (v *V2Client) Get(path string) (*http.Response, error) {
	return v.DoRequest(http.MethodGet, path, nil)
}

// Post performs a POST request
func (v *V2Client) Post(path string, body interface{}) (*http.Response, error) {
	return v.DoRequest(http.MethodPost, path, body)
}

// Put performs a PUT request
func (v *V2Client) Put(path string, body interface{}) (*http.Response, error) {
	return v.DoRequest(http.MethodPut, path, body)
}

// Delete performs a DELETE request
func (v *V2Client) Delete(path string) (*http.Response, error) {
	return v.DoRequest(http.MethodDelete, path, nil)
}
