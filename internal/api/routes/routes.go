package routes

import (
	"github.com/gin-gonic/gin"

	"aegis/internal/api/handlers"
	"aegis/internal/chat"
)

func Register(router *gin.Engine, authMiddleware gin.HandlerFunc, chatService *chat.ChatService) {
	router.GET("/health", handlers.Health)

	if authMiddleware != nil && chatService != nil {
		protected := router.Group("")
		protected.Use(authMiddleware)
		RegisterChatRoutes(protected, chatService)
		RegisterSessionRoutes(protected, chatService)
	}
}
