package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port           string
	DBPath         string
	CallbackSecret string
	CallbackURL    string

	ProviderTimeout time.Duration
	PollInterval    time.Duration
	ExpiryInterval  time.Duration

	OrderTTL time.Duration
	QrisTTL  time.Duration

	SimLatency   time.Duration
	PartnerDelay time.Duration
}

func Load() Config {
	port := str("PORT", "8080")
	return Config{
		Port:            port,
		DBPath:          str("DB_PATH", "outlet.db"),
		CallbackSecret:  str("CALLBACK_SECRET", "local-secret"),
		CallbackURL:     str("CALLBACK_URL", "http://localhost:"+port+"/payments/callback"),
		ProviderTimeout: ms("PROVIDER_TIMEOUT_MS", 3000),
		PollInterval:    ms("POLL_INTERVAL_MS", 10000),
		ExpiryInterval:  ms("EXPIRY_INTERVAL_MS", 30000),
		OrderTTL:        ms("ORDER_TTL_MS", 15*60*1000),
		QrisTTL:         ms("QRIS_TTL_MS", 5*60*1000),
		SimLatency:      ms("SIM_LATENCY_MS", 150),
		PartnerDelay:    ms("PARTNER_DELAY_MS", 300),
	}
}

func str(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func ms(k string, def int) time.Duration {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return time.Duration(v) * time.Millisecond
	}
	return time.Duration(def) * time.Millisecond
}
