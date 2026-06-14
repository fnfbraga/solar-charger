package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type SerializableCookie struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain"`
	Path     string    `json:"path"`
	Expires  time.Time `json:"expires"`
	Secure   bool      `json:"secure"`
	HttpOnly bool      `json:"http_only"`
}

type SolarData struct {
	IsOnline  bool    `json:"IsOnline"`
	AllOnline bool    `json:"AllOnline"`
	P_Grid    float64 `json:"P_Grid"`
	P_Load    float64 `json:"P_Load"`
	P_Batt    float64 `json:"P_Batt"`
	SOC       float64 `json:"SOC"`
	P_PV      float64 `json:"P_PV"`
}

type SolarClient struct {
	username   string
	password   string
	cookieFile string
	pvSystemId string
	client     *http.Client
	jar        *cookiejar.Jar
	mu         sync.Mutex
}

func NewSolarClient(username, password, cookieFile string) (*SolarClient, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create cookie jar: %w", err)
	}

	sc := &SolarClient{
		username:   username,
		password:   password,
		cookieFile: cookieFile,
		jar:        jar,
		client: &http.Client{
			Jar:     jar,
			Timeout: 10 * time.Second,
		},
	}

	// Try to load cached cookies and pvSystemId
	_ = sc.LoadSession()

	return sc, nil
}

func (s *SolarClient) LoadSession() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.cookieFile)
	if err != nil {
		return err
	}

	var session struct {
		Cookies    []SerializableCookie `json:"cookies"`
		PvSystemId string               `json:"pv_system_id"`
	}

	if err := json.Unmarshal(data, &session); err != nil {
		return err
	}

	s.pvSystemId = session.PvSystemId

	u, _ := url.Parse("https://www.solarweb.com")
	var httpCookies []*http.Cookie
	for _, c := range session.Cookies {
		httpCookies = append(httpCookies, &http.Cookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Expires:  c.Expires,
			Secure:   c.Secure,
			HttpOnly: c.HttpOnly,
		})
	}
	s.jar.SetCookies(u, httpCookies)
	return nil
}

func (s *SolarClient) SaveSession() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, _ := url.Parse("https://www.solarweb.com")
	httpCookies := s.jar.Cookies(u)

	var serializableCookies []SerializableCookie
	for _, c := range httpCookies {
		serializableCookies = append(serializableCookies, SerializableCookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Expires:  c.Expires,
			Secure:   c.Secure,
			HttpOnly: c.HttpOnly,
		})
	}

	session := struct {
		Cookies    []SerializableCookie `json:"cookies"`
		PvSystemId string               `json:"pv_system_id"`
	}{
		Cookies:    serializableCookies,
		PvSystemId: s.pvSystemId,
	}

	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(s.cookieFile, data, 0644)
}

func (s *SolarClient) Login() error {
	log.Println("Solarweb Client: Starting login process...")

	// Create a new client to get a fresh session for authentication redirection
	authJar, _ := cookiejar.New(nil)
	authClient := &http.Client{
		Jar:     authJar,
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// Follow redirects
			return nil
		},
	}

	// 1. GET ExternalLogin to initiate WSO2 session
	req, err := http.NewRequest("GET", "https://www.solarweb.com/Account/ExternalLogin", nil)
	if err != nil {
		return fmt.Errorf("failed to create GET request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")

	resp, err := authClient.Do(req)
	if err != nil {
		return fmt.Errorf("GET /Account/ExternalLogin failed: %w", err)
	}
	defer resp.Body.Close()

	if strings.Contains(resp.Request.URL.String(), "maintenance.solarweb.com") {
		return fmt.Errorf("Fronius Solar.web is down for maintenance")
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read GET response: %w", err)
	}
	bodyString := string(bodyBytes)

	// Helper to extract input values robustly
	extractVal := func(body, name string) string {
		reTag := regexp.MustCompile(`(?i)<input[^>]*name=["']?` + regexp.QuoteMeta(name) + `["']?[^>]*>`)
		tag := reTag.FindString(body)
		if tag == "" {
			return ""
		}
		reVal := regexp.MustCompile(`(?i)value=["']([^"']*)["']`)
		matches := reVal.FindStringSubmatch(tag)
		if len(matches) > 1 {
			return matches[1]
		}
		reValNoQuote := regexp.MustCompile(`(?i)value=([^>\s]+)`)
		matches = reValNoQuote.FindStringSubmatch(tag)
		if len(matches) > 1 {
			return strings.Trim(matches[1], `/>'" `)
		}
		return ""
	}

	sessionDataKey := extractVal(bodyString, "sessionDataKey")
	tenantDomain := extractVal(bodyString, "tenantDomain")
	authenticators := extractVal(bodyString, "authenticators")
	allLoginParams := extractVal(bodyString, "allLoginParams")

	if sessionDataKey == "" {
		return fmt.Errorf("failed to parse WSO2 authorization parameters")
	}

	// 2. POST credentials to commonauth
	form := url.Values{}
	form.Add("sessionDataKey", sessionDataKey)
	form.Add("tenantDomain", tenantDomain)
	form.Add("authenticators", authenticators)
	form.Add("allLoginParams", allLoginParams)
	form.Add("usernameUserInput", s.username)
	form.Add("username", s.username)
	form.Add("password", s.password)

	postURL := "https://login.fronius.com/commonauth"
	postReq, err := http.NewRequest("POST", postURL, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("failed to create POST request: %w", err)
	}
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postReq.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	postReq.Header.Set("Referer", resp.Request.URL.String())

	postResp, err := authClient.Do(postReq)
	if err != nil {
		return fmt.Errorf("POST /commonauth failed: %w", err)
	}
	defer postResp.Body.Close()

	postBodyBytes, err := io.ReadAll(postResp.Body)
	if err != nil {
		return fmt.Errorf("failed to read POST response: %w", err)
	}
	postBodyString := string(postBodyBytes)

	if !strings.Contains(postResp.Request.URL.String(), "oauth2/authorize") {
		return fmt.Errorf("authentication failed, landed on: %s", postResp.Request.URL.String())
	}

	// 3. Extract inputs from the authorize redirect page
	code := extractVal(postBodyString, "code")
	idToken := extractVal(postBodyString, "id_token")
	state := extractVal(postBodyString, "state")
	authenticatedIdPs := extractVal(postBodyString, "AuthenticatedIdPs")
	sessionState := extractVal(postBodyString, "session_state")

	if code == "" || idToken == "" {
		return fmt.Errorf("failed to extract OAuth tokens from authorization response")
	}

	// 4. POST the token and code back to Solar.web ExternalLoginCallback
	callbackForm := url.Values{}
	callbackForm.Add("code", code)
	callbackForm.Add("id_token", idToken)
	callbackForm.Add("state", state)
	callbackForm.Add("AuthenticatedIdPs", authenticatedIdPs)
	callbackForm.Add("session_state", sessionState)

	callbackURL := "https://www.solarweb.com/Account/ExternalLoginCallback"
	callbackReq, err := http.NewRequest("POST", callbackURL, strings.NewReader(callbackForm.Encode()))
	if err != nil {
		return fmt.Errorf("failed to create callback request: %w", err)
	}
	callbackReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	callbackReq.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	callbackReq.Header.Set("Referer", postResp.Request.URL.String())

	callbackResp, err := authClient.Do(callbackReq)
	if err != nil {
		return fmt.Errorf("POST /Account/ExternalLoginCallback failed: %w", err)
	}
	defer callbackResp.Body.Close()

	// Drain callback response
	_, _ = io.Copy(io.Discard, callbackResp.Body)

	// Verify we landed on solarweb.com successfully and extract pvSystemId
	landingURL := callbackResp.Request.URL.String()
	if strings.Contains(landingURL, "maintenance.solarweb.com") {
		return fmt.Errorf("Fronius Solar.web is down for maintenance")
	}
	if !strings.Contains(landingURL, "solarweb.com") {
		return fmt.Errorf("login callback landed outside solarweb: %s", landingURL)
	}

	// Parse pvSystemId from landing URL
	rePV := regexp.MustCompile(`pvSystemId=([a-f0-9\-]+)`)
	matches := rePV.FindStringSubmatch(landingURL)
	if len(matches) > 1 {
		s.pvSystemId = matches[1]
		log.Printf("Solarweb Client: Found pvSystemId: %s", s.pvSystemId)
	} else {
		return fmt.Errorf("could not find pvSystemId in landing URL: %s", landingURL)
	}

	// Transfer cookies from authentication client jar to main client jar
	u, _ := url.Parse("https://www.solarweb.com")
	s.jar.SetCookies(u, authJar.Cookies(u))

	// Save session
	if err := s.SaveSession(); err != nil {
		log.Printf("Solarweb Client: Warning, failed to save session file: %v", err)
	}

	log.Println("Solarweb Client: Login successful!")
	return nil
}

func (s *SolarClient) FetchCompareData() (*SolarData, error) {
	if s.pvSystemId == "" {
		if err := s.Login(); err != nil {
			return nil, err
		}
	}

	// Function to execute the API call
	executeFetch := func() (*SolarData, error) {
		u := fmt.Sprintf("https://www.solarweb.com/ActualData/GetCompareDataForPvSystem?pvSystemId=%s", s.pvSystemId)
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
		req.Header.Set("Accept", "application/json, text/plain, */*")
		req.Header.Set("Referer", "https://www.solarweb.com/PvSystems/PvSystem?pvSystemId="+s.pvSystemId)

		resp, err := s.client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("request returned status %d", resp.StatusCode)
		}

		bodyBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}

		// Check if the response is actually HTML (which means session expired and redirected to login.do)
		if strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
			return nil, fmt.Errorf("received HTML response instead of JSON (session expired)")
		}

		var data SolarData
		if err := json.Unmarshal(bodyBytes, &data); err != nil {
			return nil, fmt.Errorf("failed to unmarshal JSON: %w", err)
		}

		return &data, nil
	}

	// Try fetching with current session
	data, err := executeFetch()
	if err != nil {
		log.Printf("Solarweb Client: Fetch failed (%v). Retrying login...", err)
		// Session might be expired, perform login and try again
		if err := s.Login(); err != nil {
			return nil, fmt.Errorf("re-login failed: %w", err)
		}
		// Retry fetch
		return executeFetch()
	}

	return data, nil
}
