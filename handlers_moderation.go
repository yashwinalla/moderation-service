package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/hivemindd/kit/errorsx"
	"github.com/hivemindd/kit/ginutil"
	"github.com/hivemindd/kit/optional"
	"github.com/hivemindd/moderation-service/internal/model"
	"go.uber.org/zap"
)

func (s *Service) Health(c *gin.Context) {
	ginutil.JSON(c, nil, "Success")
}

func (s *Service) ModeratePost(c *gin.Context) {
	ctx := c.Request.Context()

	var req ModeratePostRequest
	err := c.BindJSON(&req)
	if err != nil {
		errMsg := "failed to decode post moderation request"
		s.Logger.Error(errMsg, zap.Error(err))
		ginutil.JSONError(c, http.StatusBadRequest, nil, errMsg+": %v", err)
		return
	}

	post, err := s.ModerationClient.ModeratePost(ctx, &model.ModeratePostArgs{
		HiveID:      optionalFromPtr(req.HiveID),
		Title:       req.Title,
		Description: req.Description,
		Honeycomb:   optionalFromPtr(req.Honeycomb),
	})
	if err != nil {
		s.Logger.Error("failed to moderate post", zap.Error(err))
		errorsx.HandleError(c, err)
		return
	}

	resp := ModeratePostResponse{
		FlaggedPhrases:          post.FlaggedPhrases,
		Moderation:              post.Moderation,
		ModerationSeverityColor: post.ModerationSeverityColor,
		Relevance:               post.Relevance,
		RelevanceToParentPost:   post.RelevanceToParentPost,
	}

	ginutil.JSON(c, resp, "Success")
}

func optionalFromPtr[T any](v *T) optional.Optional[T] {
	if v == nil {
		return optional.Optional[T]{}
	}
	return optional.NewOptional(*v)
}
