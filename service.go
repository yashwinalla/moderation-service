package handlers

import (
	"github.com/hivemindd/kit/gcs"
	"github.com/hivemindd/moderation-service/config"
	"github.com/hivemindd/moderation-service/internal/moderation"
	"github.com/hivemindd/moderation-service/internal/store"
	"go.opentelemetry.io/otel/sdk/trace"
	"go.uber.org/zap"
)

// Service struct holds all variables common to all handlers.
// That is why members have to be safe for concurrent use and do not cause race conditions!
type Service struct {
	ServiceName      string
	Config           *config.Config
	ModerationClient *moderation.ModerationClient
	Logger           *zap.Logger
	Db               *store.PostgresStore
	TracerProvider   *trace.TracerProvider
	GCSClient        *gcs.GCSClient
}
