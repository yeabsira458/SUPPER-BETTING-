package payments

// Factory builds all payment providers and services from configuration.
// Call BuildProviders once during application startup and pass the returned
// DepositService / WithdrawalService to the GatewayHandler.

import (
	"database/sql"
	"os"
	"time"

	"github.com/betting-platform/internal/core/usecase/wallet"
	"github.com/betting-platform/internal/infrastructure/repository/postgres"
	"github.com/shopspring/decimal"
)

// Config holds all provider credentials sourced from environment variables.
// Fields are populated by LoadConfig() so callers only need to call BuildAll.
type Config struct {
	// Telebirr (Ethiopian Telecom)
	TelebirrAppID         string
	TelebirrAppKey        string
	TelebirrWebhookSecret string
	TelebirrAccountNo     string

	// CBE Birr (Commercial Bank of Ethiopia)
	CBEMerchantID    string
	CBESecretKey     string
	CBEWebhookSecret string
	CBEAccountNo     string

	// M-Pesa Daraja (Safaricom Kenya)
	MPesaConsumerKey        string
	MPesaConsumerSecret     string
	MPesaShortCode          string
	MPesaPassKey            string
	MPesaInitiatorName      string
	MPesaSecurityCredential string
	MPesaEnvironment        string
	MPesaCallbackURL        string
	MPesaB2CResultURL       string
	MPesaB2CTimeoutURL      string

	// Flutterwave (Nigeria / Ghana)
	FlutterwaveSecretKey     string
	FlutterwavePublicKey     string
	FlutterwaveWebhookSecret string
	FlutterwaveBaseURL       string
	FlutterwaveTimeout       time.Duration

	// Business rules
	MinDeposit    decimal.Decimal // default 10
	AutoThreshold decimal.Decimal // withdrawals below this auto-dispatch (default 200)
}

// LoadConfig reads all payment-related env vars into a Config.
func LoadConfig() Config {
	threshold, _ := decimal.NewFromString(getenv("WITHDRAWAL_AUTO_THRESHOLD", "200"))
	minDep, _ := decimal.NewFromString(getenv("MIN_DEPOSIT", "10"))

	return Config{
		TelebirrAppID:         getenv("TELEBIRR_APP_ID", ""),
		TelebirrAppKey:        getenv("TELEBIRR_APP_KEY", ""),
		TelebirrWebhookSecret: getenv("TELEBIRR_WEBHOOK_SECRET", ""),
		TelebirrAccountNo:     getenv("TELEBIRR_ACCOUNT_NO", "+251 911 000 111"),

		CBEMerchantID:    getenv("CBE_MERCHANT_ID", ""),
		CBESecretKey:     getenv("CBE_SECRET_KEY", ""),
		CBEWebhookSecret: getenv("CBE_WEBHOOK_SECRET", ""),
		CBEAccountNo:     getenv("CBE_ACCOUNT_NO", "1000 4589 22109"),

		MPesaConsumerKey:        getenv("MPESA_CONSUMER_KEY", ""),
		MPesaConsumerSecret:     getenv("MPESA_CONSUMER_SECRET", ""),
		MPesaShortCode:          getenv("MPESA_SHORTCODE", ""),
		MPesaPassKey:            getenv("MPESA_PASSKEY", ""),
		MPesaInitiatorName:      getenv("MPESA_INITIATOR_NAME", ""),
		MPesaSecurityCredential: getenv("MPESA_SECURITY_CREDENTIAL", ""),
		MPesaEnvironment:        getenv("MPESA_ENVIRONMENT", "sandbox"),
		MPesaCallbackURL:        getenv("MPESA_CALLBACK_URL", ""),
		MPesaB2CResultURL:       getenv("MPESA_RESULT_URL", ""),
		MPesaB2CTimeoutURL:      getenv("MPESA_TIMEOUT_URL", ""),

		FlutterwaveSecretKey:     getenv("FLUTTERWAVE_SECRET_KEY", ""),
		FlutterwavePublicKey:     getenv("FLUTTERWAVE_PUBLIC_KEY", ""),
		FlutterwaveWebhookSecret: getenv("FLUTTERWAVE_WEBHOOK_SECRET", ""),
		FlutterwaveBaseURL:       getenv("FLUTTERWAVE_BASE_URL", "https://api.flutterwave.com/v3"),

		MinDeposit:    minDep,
		AutoThreshold: threshold,
	}
}

// BuildAll constructs all providers plus the DepositService and
// WithdrawalService.  Pass db=nil to operate in in-memory/cache-only mode.
func BuildAll(
	cfg Config,
	db *sql.DB,
	walletSvc *wallet.Service,
	mpesaRepo *postgres.MPesaDepositRepository,
	fwRepo *postgres.FlutterwaveDepositRepository,
) (*DepositService, *WithdrawalService, map[string]Provider) {
	providers := map[string]Provider{}

	// Telebirr
	providers["TELEBIRR"] = NewTelebirrProvider(TelebirrConfig{
		AppID:         cfg.TelebirrAppID,
		AppKey:        cfg.TelebirrAppKey,
		WebhookSecret: cfg.TelebirrWebhookSecret,
		AccountNo:     cfg.TelebirrAccountNo,
	})

	// CBE Birr
	providers["CBE"] = NewCBEBirrProvider(CBEBirrConfig{
		MerchantID:    cfg.CBEMerchantID,
		SecretKey:     cfg.CBESecretKey,
		WebhookSecret: cfg.CBEWebhookSecret,
		AccountNo:     cfg.CBEAccountNo,
	})

	// M-Pesa
	providers["MPESA"] = NewMPesaProvider(MPesaProviderConfig{
		ConsumerKey:        cfg.MPesaConsumerKey,
		ConsumerSecret:     cfg.MPesaConsumerSecret,
		ShortCode:          cfg.MPesaShortCode,
		PassKey:            cfg.MPesaPassKey,
		InitiatorName:      cfg.MPesaInitiatorName,
		SecurityCredential: cfg.MPesaSecurityCredential,
		Environment:        cfg.MPesaEnvironment,
		CallbackURL:        cfg.MPesaCallbackURL,
		B2CResultURL:       cfg.MPesaB2CResultURL,
		B2CTimeoutURL:      cfg.MPesaB2CTimeoutURL,
	})

	// Flutterwave
	providers["FLUTTERWAVE"] = NewFlutterwaveProvider(FlutterwaveProviderConfig{
		SecretKey:     cfg.FlutterwaveSecretKey,
		PublicKey:     cfg.FlutterwavePublicKey,
		WebhookSecret: cfg.FlutterwaveWebhookSecret,
		BaseURL:       cfg.FlutterwaveBaseURL,
	})

	depositSvc := NewDepositService(db, walletSvc, mpesaRepo, fwRepo, providers, cfg.MinDeposit)
	withdrawalSvc := NewWithdrawalService(db, walletSvc, providers, cfg.AutoThreshold)

	return depositSvc, withdrawalSvc, providers
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
