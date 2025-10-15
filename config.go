package config

type Config struct {
	DatabaseURI         string   `envconfig:"DATABASE_URI" required:"true"`
	Firebase            Firebase `envconfig:"FIREBASE" required:"true"`
	GCSBucketName       string   `envconfig:"GCS_BUCKET_NAME" required:"true"`
	HiveServiceGRPCAddr string   `envconfig:"HIVE_SERVICE_GRPC_ADDR" required:"true"`
	LlmModel            string   `envconfig:"MODERATION_LLM_MODEL" required:"true"`
	OpenRouterAPIKey    string   `envconfig:"MODERATION_OPEN_ROUTER_API_KEY" required:"true"`
	OpenRouterURL       string   `envconfig:"MODERATION_OPEN_ROUTER_URL" required:"true"`
	OTLPEndpoint        string   `envconfig:"OTLP_TRACES_ENDPOINT" required:"false"`
	VisionModel         string   `envconfig:"MODERATION_VISION_MODEL" required:"true"`
	YoutubeAPIKey       string   `envconfig:"MODERATION_YOUTUBE_API_KEY" required:"true"`
	Rabbit              Rabbit   `envconfig:"RABBIT" required:"true"`
	SentryDSN           string   `envconfig:"SENTRY_DSN" required:"true"`
	ServerPort          string   `envconfig:"MODERATION_SERVICE_SERVER_PORT" required:"true"`
	WebAppURL           string   `envconfig:"WEB_APP_URL" required:"true"`
}
type Firebase struct {
	PrivateKey string `envconfig:"PRIVATE_KEY" required:"true"`
	ProjectID  string `envconfig:"PROJECT_ID" required:"true"`
}

type Rabbit struct {
	URI         string `envconfig:"URI" required:"true"`
	EMAIL_QUEUE string `envconfig:"EMAIL_QUEUE" required:"true"`
}
