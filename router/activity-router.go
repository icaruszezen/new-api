package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"

	"github.com/gin-gonic/gin"
)

func registerActivityRoutes(apiRouter *gin.RouterGroup) {
	userRoute := apiRouter.Group("/activity")
	userRoute.Use(middleware.UserAuth(), middleware.DisableCache())
	{
		userRoute.GET("/overview", controller.GetActivityOverview)
		userRoute.GET("/records/self", controller.GetSelfActivityRecords)
		userRoute.POST("/draw", middleware.UserCriticalRateLimit("activity-draw"), controller.DrawActivityWheel)
	}

	// Prize images are immutable content-addressed blobs with ETag + private Cache-Control;
	// keep them outside DisableCache() to avoid conflicting Pragma/Expires headers, and
	// rate-limit per authenticated user rather than IP-wide DownloadRateLimit.
	imageRoute := apiRouter.Group("/activity")
	imageRoute.Use(middleware.UserAuth(), middleware.ActivityImageRateLimit())
	{
		imageRoute.GET("/images/:id", controller.GetActivityPrizeImage)
	}

	adminRoute := apiRouter.Group("/activity/admin")
	adminRoute.Use(middleware.AdminAuth(), middleware.DisableCache())
	{
		adminRoute.GET("/config", controller.AdminGetActivityConfig)
		adminRoute.GET("/records", controller.AdminGetActivityRecords)
		adminRoute.GET("/records/verify", controller.AdminVerifyActivityRedeemCode)
		adminRoute.POST("/records/:id/claim", controller.AdminClaimActivityRecord)
		adminRoute.POST("/records/:id/revoke", controller.AdminRevokeActivityRecordClaim)
	}

	rootRoute := apiRouter.Group("/activity/admin")
	rootRoute.Use(middleware.RootAuth(), middleware.DisableCache())
	{
		rootRoute.PUT("/config", controller.RootUpdateActivityConfig)
		rootRoute.PUT("/prizes", controller.RootUpdateActivityPrizes)
		rootRoute.POST("/images", middleware.UploadRateLimit(), controller.RootUploadActivityPrizeImage)
		rootRoute.POST("/rounds/reset", controller.RootResetActivityRound)
		rootRoute.POST("/chances/adjust", controller.RootAdjustActivityUserDraws)
		rootRoute.GET("/chances/logs", controller.RootGetActivityChanceLogs)
	}
}
