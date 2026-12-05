package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type EmailAPIPolicy struct {
	Limit  int32
	Window time.Duration
}
type EmailAPI struct {
	Enabled                                                    bool
	WriterDatabaseURL, ConsumerDatabaseURL, LimiterDatabaseURL string
	ActiveKeyID, QueueKeysJSON, LimiterKeyBase64, NetworkMode  string
	IPv4Prefix, IPv6Prefix                                     int
	QueueTTL                                                   time.Duration
	Ingress, RequestEmail, RequestNetwork, ConfirmNetwork      EmailAPIPolicy
}

func LoadEmailAPI() (EmailAPI, error) {
	var c EmailAPI
	raw := strings.TrimSpace(os.Getenv("LMS_EMAIL_API_ENABLED"))
	switch raw {
	case "", "false":
		return c, nil
	case "true":
		c.Enabled = true
	default:
		return c, fmt.Errorf("LMS_EMAIL_API_ENABLED must be true or false")
	}
	get := func(name string) string { return strings.TrimSpace(os.Getenv(name)) }
	c.WriterDatabaseURL = get("LMS_EMAIL_API_WRITER_DATABASE_URL")
	c.ConsumerDatabaseURL = get("LMS_EMAIL_API_CONSUMER_DATABASE_URL")
	c.LimiterDatabaseURL = get("LMS_EMAIL_API_LIMITER_DATABASE_URL")
	c.ActiveKeyID = get("LMS_EMAIL_QUEUE_ACTIVE_KEY_ID")
	c.QueueKeysJSON = get("LMS_EMAIL_QUEUE_KEYS_JSON")
	c.LimiterKeyBase64 = get("LMS_EMAIL_LIMITER_KEY_BASE64")
	c.NetworkMode = get("LMS_EMAIL_API_NETWORK_MODE")
	for _, item := range []struct{ name, value string }{
		{"LMS_EMAIL_API_WRITER_DATABASE_URL", c.WriterDatabaseURL}, {"LMS_EMAIL_API_CONSUMER_DATABASE_URL", c.ConsumerDatabaseURL}, {"LMS_EMAIL_API_LIMITER_DATABASE_URL", c.LimiterDatabaseURL},
		{"LMS_EMAIL_QUEUE_ACTIVE_KEY_ID", c.ActiveKeyID}, {"LMS_EMAIL_QUEUE_KEYS_JSON", c.QueueKeysJSON}, {"LMS_EMAIL_LIMITER_KEY_BASE64", c.LimiterKeyBase64},
	} {
		if item.value == "" {
			return EmailAPI{}, fmt.Errorf("%s is required", item.name)
		}
	}
	if c.NetworkMode != "direct" {
		return EmailAPI{}, fmt.Errorf("LMS_EMAIL_API_NETWORK_MODE must be direct")
	}
	for _, item := range []struct {
		name   string
		max    int
		target *int
	}{{"LMS_EMAIL_API_IPV4_PREFIX", 32, &c.IPv4Prefix}, {"LMS_EMAIL_API_IPV6_PREFIX", 128, &c.IPv6Prefix}} {
		n, err := strconv.Atoi(get(item.name))
		if err != nil || n < 0 || n > item.max {
			return EmailAPI{}, fmt.Errorf("%s is invalid", item.name)
		}
		*item.target = n
	}
	ttl, err := time.ParseDuration(get("LMS_EMAIL_QUEUE_TTL"))
	if err != nil || ttl <= 0 {
		return EmailAPI{}, fmt.Errorf("LMS_EMAIL_QUEUE_TTL must be positive")
	}
	c.QueueTTL = ttl
	for _, item := range []struct {
		name   string
		policy *EmailAPIPolicy
	}{
		{"LMS_EMAIL_INGRESS", &c.Ingress}, {"LMS_EMAIL_REQUEST_ADDRESS", &c.RequestEmail}, {"LMS_EMAIL_REQUEST_NETWORK", &c.RequestNetwork}, {"LMS_EMAIL_CONFIRM_NETWORK", &c.ConfirmNetwork},
	} {
		limit, err := strconv.ParseInt(get(item.name+"_LIMIT"), 10, 32)
		if err != nil || limit <= 0 {
			return EmailAPI{}, fmt.Errorf("%s_LIMIT must be positive", item.name)
		}
		window, err := time.ParseDuration(get(item.name + "_WINDOW"))
		if err != nil || window < time.Millisecond || window > 365*24*time.Hour || window%time.Millisecond != 0 {
			return EmailAPI{}, fmt.Errorf("%s_WINDOW is invalid", item.name)
		}
		*item.policy = EmailAPIPolicy{Limit: int32(limit), Window: window}
	}
	return c, nil
}
