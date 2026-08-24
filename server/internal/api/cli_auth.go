package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// handleCliRedeem converte um ticket XAUTH de uso único em JWE para o xg.
// O ticket expira rapidamente e nunca é aceito duas vezes.
func (a *App) handleCliRedeem(c *gin.Context) {
	if a.Tokens == nil || a.Handoff == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	ticket := strings.TrimSpace(c.Query("ticket"))
	if ticket == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ticket obrigatório"})
		return
	}
	token, ok := a.Handoff.Redeem(ticket)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "ticket inválido ou expirado"})
		return
	}
	if _, err := a.Tokens.Parse(token); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "sessão inválida ou expirada"})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"token": token})
}
