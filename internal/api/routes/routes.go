package routes

import (
	"github.com/gin-gonic/gin"

	"aegis/internal/api/handlers"
)

func Register(router *gin.Engine) {
	router.GET("/health", handlers.Health)
}
