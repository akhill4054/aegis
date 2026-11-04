package middleware

import "github.com/gin-gonic/gin"

func Register(router *gin.Engine) {
	router.Use(gin.Logger(), gin.Recovery())
}
