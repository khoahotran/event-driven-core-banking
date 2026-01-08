package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/khoahotran/event-driven-core-banking/internal/application"
	"github.com/khoahotran/event-driven-core-banking/internal/infrastructure/firestore"
)

type Router struct {
	svc       *application.AccountService
	readModel *firestore.ProjectionRepository
	// In CQRS, Query Side should come from ProjectionRepo.
	// But handlers need access.
}

func NewRouter(svc *application.AccountService, readModel *firestore.ProjectionRepository) *Router {
	return &Router{svc: svc, readModel: readModel}
}

func (r *Router) SetupRoutes(engine *gin.Engine) {
	engine.POST("/accounts", r.createAccount)
	engine.POST("/accounts/:id/deposit", r.deposit)
	engine.POST("/accounts/:id/withdraw", r.withdraw)
	engine.POST("/transfers", r.transfer)

	engine.GET("/accounts/:id", r.getAccount)
}

// Request Models
type CreateAccountReq struct {
	Owner string `json:"owner" binding:"required"`
	CmdID string `json:"cmd_id" binding:"required"`
}

type AmountReq struct {
	Amount int64  `json:"amount" binding:"required,gt=0"`
	CmdID  string `json:"cmd_id" binding:"required"`
}

type TransferReq struct {
	From   uuid.UUID `json:"from" binding:"required"`
	To     uuid.UUID `json:"to" binding:"required"`
	Amount int64     `json:"amount" binding:"required,gt=0"`
	CmdID  string    `json:"cmd_id" binding:"required"`
}

// Handlers

func (r *Router) createAccount(c *gin.Context) {
	var req CreateAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	id := uuid.New()
	if err := r.svc.OpenAccount(c.Request.Context(), id, req.Owner, req.CmdID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (r *Router) deposit(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account id"})
		return
	}

	var req AmountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := r.svc.Deposit(c.Request.Context(), id, req.Amount, req.CmdID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "accepted"})
}

func (r *Router) withdraw(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account id"})
		return
	}

	var req AmountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := r.svc.Withdraw(c.Request.Context(), id, req.Amount, req.CmdID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "accepted"})
}

func (r *Router) transfer(c *gin.Context) {
	var req TransferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	txID := uuid.New()
	// Start Transfer on From Account
	if err := r.svc.StartTransfer(c.Request.Context(), req.From, req.To, req.Amount, txID, req.CmdID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusAccepted, gin.H{"tx_id": txID, "status": "transfer_started"})
}

func (r *Router) getAccount(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account id"})
		return
	}

	// Query Read Model
	owner, balance, isFrozen, err := r.readModel.GetAccount(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "account not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":        id,
		"owner":     owner,
		"balance":   balance,
		"is_frozen": isFrozen,
	})
}
