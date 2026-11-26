package config

import (
	"math"
	"testing"
)

func TestWeeklyQuotaConfigDefaults(t *testing.T) {
	c := DefaultConfig()
	if c.WeeklyQuota.Enabled {
		t.Fatal("expected weekly quota to be disabled by default")
	}
	if pct := c.WeeklyQuota.EffectiveMinRemainingPct(); pct != 10.0 {
		t.Fatalf("expected default min remaining pct 10.0, got %v", pct)
	}
}

func TestWeeklyQuotaValidation(t *testing.T) {
	validHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	f := func(v float64) *float64 { return &v }

	tests := []struct {
		name    string
		mutate  func(*Config)
		wantErr bool
	}{
		{
			name: "valid disabled default",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{}
			},
			wantErr: false,
		},
		{
			name: "valid enabled with providers and default threshold",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{
					Enabled:   true,
					Providers: []string{"claude", "codex"},
				}
			},
			wantErr: false,
		},
		{
			name: "valid enabled with provider aliases and custom threshold",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{
					Enabled:           true,
					MinRemainingPct:   f(15.5),
					Providers:         []string{"anthropic", "chatgpt", "gemini"},
					ApprovalTokenHash: validHash,
				}
			},
			wantErr: false,
		},
		{
			name: "boundary 0 pct is valid",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{
					MinRemainingPct: f(0),
					Providers:       []string{"claude"},
				}
			},
			wantErr: false,
		},
		{
			name: "boundary 100 pct is valid",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{
					MinRemainingPct: f(100),
					Providers:       []string{"claude"},
				}
			},
			wantErr: false,
		},
		{
			name: "negative threshold rejected",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{
					MinRemainingPct: f(-0.1),
					Providers:       []string{"claude"},
				}
			},
			wantErr: true,
		},
		{
			name: "over 100 threshold rejected",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{
					MinRemainingPct: f(100.1),
					Providers:       []string{"claude"},
				}
			},
			wantErr: true,
		},
		{
			name: "nan threshold rejected",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{
					MinRemainingPct: f(math.NaN()),
					Providers:       []string{"claude"},
				}
			},
			wantErr: true,
		},
		{
			name: "unknown provider rejected",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{
					Providers: []string{"claude", "nonexistent-provider"},
				}
			},
			wantErr: true,
		},
		{
			name: "duplicate provider rejected",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{
					Providers: []string{"claude", "claude"},
				}
			},
			wantErr: true,
		},
		{
			name: "duplicate provider alias rejected",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{
					Providers: []string{"claude", "anthropic"},
				}
			},
			wantErr: true,
		},
		{
			name: "invalid approval token hash length",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{
					Providers:         []string{"claude"},
					ApprovalTokenHash: "tooshort",
				}
			},
			wantErr: true,
		},
		{
			name: "non-hex approval token hash",
			mutate: func(c *Config) {
				c.WeeklyQuota = WeeklyQuotaConfig{
					Providers:         []string{"claude"},
					ApprovalTokenHash: "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz",
				}
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := DefaultConfig()
			tt.mutate(c)
			err := c.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestWeeklyQuotaProtects(t *testing.T) {
	wq := WeeklyQuotaConfig{
		Enabled:   true,
		Providers: []string{"anthropic", "codex"},
	}
	if !wq.Protects("claude") {
		t.Fatal("expected wq to protect claude via alias anthropic")
	}
	if !wq.Protects("codex") {
		t.Fatal("expected wq to protect codex")
	}
	if !wq.Protects("chatgpt") {
		t.Fatal("expected wq to protect chatgpt via alias codex")
	}
	if wq.Protects("agy") {
		t.Fatal("did not expect wq to protect agy")
	}

	wq.Enabled = false
	if wq.Protects("claude") {
		t.Fatal("disabled wq should protect nothing")
	}
}
