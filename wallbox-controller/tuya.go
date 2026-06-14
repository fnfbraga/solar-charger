package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"
	"github.com/tuya/tuya-cloud-sdk-go/api/common"
	"github.com/tuya/tuya-cloud-sdk-go/api/device"
	"github.com/tuya/tuya-cloud-sdk-go/config"
	"github.com/tuya/tuya-cloud-sdk-go/pkg/tylog"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Property represents a single property entry in the Tuya device shadow response
type Property struct {
	Code       string      `json:"code"`
	CustomName string      `json:"custom_name"`
	DpID       int         `json:"dp_id"`
	Time       int64       `json:"time"`
	Type       string      `json:"type"`
	Value      interface{} `json:"value"`
}

// ThingShadowProperties represents the structure of the properties field
type ThingShadowProperties struct {
	Properties []Property `json:"properties"`
}

// ShadowPropertiesRequest implements common.APIRequest for the Thing Shadow properties endpoint
type ShadowPropertiesRequest struct {
	DeviceID string
}

// Method returns the HTTP method (GET)
func (r *ShadowPropertiesRequest) Method() string {
	return "GET"
}

// API returns the request URI path
func (r *ShadowPropertiesRequest) API() string {
	return fmt.Sprintf("/v2.0/cloud/thing/%s/shadow/properties", r.DeviceID)
}

// TuyaClient manages the Tuya API configuration and queries.
type TuyaClient struct {
	deviceID string
}

// NewTuyaClient creates and initializes a TuyaClient using env variables.
func NewTuyaClient() (*TuyaClient, error) {
	err := godotenv.Load(".env")
	if err != nil {
		log.Println("Warning: No .env file found, reading from system environment")
	}

	accessID := os.Getenv("ACCESS_ID")
	accessKey := os.Getenv("ACCESS_SECRET")
	deviceID := os.Getenv("DEVICE_ID")

	if accessID == "" || accessKey == "" {
		return nil, fmt.Errorf("ACCESS_ID and ACCESS_SECRET must be set")
	}
	if deviceID == "" {
		return nil, fmt.Errorf("DEVICE_ID must be set")
	}

	// Initialize the Tuya Cloud Client
	config.SetEnv(Endpoint, accessID, accessKey)
	// Silence verbose SDK logging
	tylog.SetGlobalLog("tysdk", false, tylog.WithLevelOption(zap.NewAtomicLevelAt(zapcore.WarnLevel)))

	return &TuyaClient{deviceID: deviceID}, nil
}

// FetchProperties retrieves the latest shadow properties of the wallbox.
func (c *TuyaClient) FetchProperties() ([]Property, error) {
	req := &ShadowPropertiesRequest{DeviceID: c.deviceID}

	var resp struct {
		Success bool            `json:"success"`
		Code    int             `json:"code"`
		Msg     string          `json:"msg"`
		T       int64           `json:"t"`
		Result  json.RawMessage `json:"result"`
	}

	err := common.DoAPIRequest(req, &resp)
	if err != nil {
		return nil, err
	}

	if !resp.Success {
		return nil, fmt.Errorf("Tuya API Error (Code %d): %s", resp.Code, resp.Msg)
	}

	var shadow ThingShadowProperties
	err = json.Unmarshal(resp.Result, &shadow)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal properties: %w", err)
	}

	return shadow.Properties, nil
}

// SendCommand issues a control command to the device (e.g. switch=true or Set16A=10)
func (c *TuyaClient) SendCommand(code string, value interface{}) error {
	// Only standard functions can be written via standard commands API
	if code == "switch" || code == "work_mode" || code == "clear_energy" {
		if code == "switch" {
			commands := []device.Command{
				{
					Code:  code,
					Value: value,
				},
			}
			resp, err := device.PostDeviceCommand(c.deviceID, commands)
			if err != nil {
				return err
			}
			if !resp.Success {
				return fmt.Errorf("command execution failed (Code %d): %s", resp.Code, resp.Msg)
			}
			return nil
		}

		// For other standard commands, bundle it with the current 'switch' value.
		props, err := c.FetchProperties()
		if err != nil {
			return fmt.Errorf("failed to fetch properties to bundle switch: %w", err)
		}

		switchVal := false
		for _, prop := range props {
			if prop.Code == "switch" {
				if v, ok := prop.Value.(bool); ok {
					switchVal = v
				}
				break
			}
		}

		commands := []device.Command{
			{
				Code:  "switch",
				Value: switchVal,
			},
			{
				Code:  code,
				Value: value,
			},
		}
		resp, err := device.PostDeviceCommand(c.deviceID, commands)
		if err != nil {
			return err
		}
		if !resp.Success {
			return fmt.Errorf("command execution failed (Code %d): %s", resp.Code, resp.Msg)
		}
		return nil
	}

	// For custom DPs (like Set16A, SetDelayTime, SetDefineTime, RFID, etc.), 
	// we must use the Thing Shadow properties issue API.
	log.Printf("[TUYA] Routing setting %s = %v to Shadow API", code, value)
	return c.SendShadowProperty(code, value)
}

// ShadowPropertyRequest issues a property write via the Thing Shadow API.
// POST /v2.0/cloud/thing/{device_id}/shadow/properties/issue
// Body: {"properties": {"RFID": false}}
// This is the API used by the SmartLife app to trigger the virtual card swipe.
type ShadowPropertyRequest struct {
	DeviceID   string
	Properties map[string]interface{}
}

func (r *ShadowPropertyRequest) Method() string { return "POST" }
func (r *ShadowPropertyRequest) API() string {
	return fmt.Sprintf("/v2.0/cloud/thing/%s/shadow/properties/issue", r.DeviceID)
}
func (r *ShadowPropertyRequest) Body() []byte {
	m := map[string]interface{}{
		"properties": r.Properties,
	}
	bs, _ := json.Marshal(m)
	return bs
}

// SendShadowProperty writes a property via the Thing Shadow API.
// This supports custom DPs (like RFID) that the standard device commands API cannot reach.
func (c *TuyaClient) SendShadowProperty(code string, value interface{}) error {
	log.Printf("[TUYA] Sending shadow property: %s = %v", code, value)

	req := &ShadowPropertyRequest{
		DeviceID:   c.deviceID,
		Properties: map[string]interface{}{code: value},
	}

	var resp struct {
		Success bool   `json:"success"`
		Code    int    `json:"code"`
		Msg     string `json:"msg"`
	}

	err := common.DoAPIRequest(req, &resp)
	if err != nil {
		return err
	}
	if !resp.Success {
		return fmt.Errorf("shadow property failed (Code %d): %s", resp.Code, resp.Msg)
	}
	return nil
}


// SendMultipleCommands issues multiple control commands to the device in a single API call.
func (c *TuyaClient) SendMultipleCommands(cmds map[string]interface{}) error {
	var commands []device.Command
	for code, val := range cmds {
		commands = append(commands, device.Command{
			Code:  code,
			Value: val,
		})
	}

	log.Printf("[TUYA] Sending commands: %+v", commands)

	resp, err := device.PostDeviceCommand(c.deviceID, commands)
	if err != nil {
		return err
	}
	if !resp.Success {
		return fmt.Errorf("commands execution failed (Code %d): %s", resp.Code, resp.Msg)
	}
	return nil
}

// DeviceSpecRequest fetches the device's instruction set / specification.
type DeviceSpecRequest struct {
	DeviceID string
}

func (r *DeviceSpecRequest) Method() string { return "GET" }
func (r *DeviceSpecRequest) API() string {
	return fmt.Sprintf("/v1.0/devices/%s/specifications", r.DeviceID)
}

// FetchDeviceSpecification returns the raw device specification JSON (instruction set, enum values, etc.)
func (c *TuyaClient) FetchDeviceSpecification() (json.RawMessage, error) {
	req := &DeviceSpecRequest{DeviceID: c.deviceID}

	var resp struct {
		Success bool            `json:"success"`
		Code    int             `json:"code"`
		Msg     string          `json:"msg"`
		Result  json.RawMessage `json:"result"`
	}

	err := common.DoAPIRequest(req, &resp)
	if err != nil {
		return nil, err
	}

	if !resp.Success {
		return nil, fmt.Errorf("Tuya API Error (Code %d): %s", resp.Code, resp.Msg)
	}

	return resp.Result, nil
}

// StopCharger executes the verified stopping sequence. It fetches current state to determine
// if the device is active, then stops it by sending RFID=false only if active.
func (c *TuyaClient) StopCharger() error {
	log.Printf("[TUYA] StopCharger initiated. Fetching current status...")
	props, err := c.FetchProperties()
	if err != nil {
		log.Printf("[TUYA] Warning: failed to fetch properties in StopCharger: %v. Will assume not charging.", err)
	}

	isActuallyCharging := false
	deviceState := ""
	for _, prop := range props {
		if prop.Code == "DeviceKw" {
			if v, ok := prop.Value.(float64); ok && v > 0.05 {
				isActuallyCharging = true
			}
		}
		if prop.Code == "DeviceState" {
			if s, ok := prop.Value.(string); ok {
				deviceState = s
			}
		}
	}

	if deviceState == "charing" || deviceState == "charging" {
		isActuallyCharging = true
	}

	log.Printf("[TUYA] StopCharger: isActuallyCharging=%t (state=%s)", isActuallyCharging, deviceState)

	// 1. Send switch=false command
	err = c.SendCommand("switch", false)
	if err != nil {
		log.Printf("[TUYA] Error sending switch=false command: %v", err)
	}

	// 2. Send switch=false shadow property
	time.Sleep(500 * time.Millisecond)
	if err := c.SendShadowProperty("switch", false); err != nil {
		log.Printf("[TUYA] Warning: Shadow API switch failed: %v", err)
	}

	// 3. Send RFID=false shadow write (card swipe) ONLY if currently active to end session
	if isActuallyCharging {
		time.Sleep(500 * time.Millisecond)
		log.Printf("[TUYA] Sending virtual card swipe (RFID=false) to stop active session")
		if err := c.SendShadowProperty("RFID", false); err != nil {
			log.Printf("[TUYA] Error sending virtual card swipe to stop: %v", err)
			return err
		}
	} else {
		log.Printf("[TUYA] Charger already idle. Skipping card swipe.")
	}
	return nil
}
