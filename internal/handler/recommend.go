package handler

import (
	"fmt"
	"net/http"

	"github.com/labstack/echo/v4"

	"book-rag-agent/internal/service/rag"
	"book-rag-agent/internal/service/search"
)

// RecommendRequest represents the request body for recommendations
type RecommendRequest struct {
	Query string `json:"query"`
}

// RecommendResponse represents the response body for recommendations
type RecommendResponse struct {
	Status          string               `json:"status"`
	Query           string               `json:"query"`
	Recommendations []rag.Recommendation `json:"recommendations"`
	Count           int                  `json:"count"`
	Error           string               `json:"error,omitempty"`
}

// RecommendHandler handles the book recommendation API endpoint
type RecommendHandler struct {
	analyzer  *search.Analyzer
	retriever *search.Retriever
	responder *rag.Responder
}

// NewRecommendHandler creates a new recommendation handler
func NewRecommendHandler(analyzer *search.Analyzer, retriever *search.Retriever, responder *rag.Responder) *RecommendHandler {
	return &RecommendHandler{
		analyzer:  analyzer,
		retriever: retriever,
		responder: responder,
	}
}

// Handle handles the POST /api/v1/recommend endpoint
func (h *RecommendHandler) Handle(c echo.Context) error {
	var req RecommendRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, RecommendResponse{
			Status: "error",
			Error:  fmt.Sprintf("invalid request: %v", err),
		})
	}

	if req.Query == "" {
		return c.JSON(http.StatusBadRequest, RecommendResponse{
			Status: "error",
			Query:  req.Query,
			Error:  "query cannot be empty",
		})
	}

	ctx := c.Request().Context()

	// Step 1: Analyze the query
	analysis, err := h.analyzer.AnalyzeQuery(ctx, req.Query)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, RecommendResponse{
			Status: "error",
			Query:  req.Query,
			Error:  fmt.Sprintf("query analysis failed: %v", err),
		})
	}

	// Step 2: Search for relevant books
	results, err := h.retriever.SearchBooks(ctx, analysis)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, RecommendResponse{
			Status: "error",
			Query:  req.Query,
			Error:  fmt.Sprintf("search failed: %v", err),
		})
	}

	// Return early if no results found
	if len(results) == 0 {
		return c.JSON(http.StatusOK, RecommendResponse{
			Status:          "success",
			Query:           req.Query,
			Recommendations: []rag.Recommendation{},
			Count:           0,
		})
	}

	// Step 3: Generate recommendations
	recommendations, err := h.responder.GenerateRecommendations(ctx, req.Query, results, 5)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, RecommendResponse{
			Status: "error",
			Query:  req.Query,
			Error:  fmt.Sprintf("recommendation generation failed: %v", err),
		})
	}

	return c.JSON(http.StatusOK, RecommendResponse{
		Status:          "success",
		Query:           req.Query,
		Recommendations: recommendations,
		Count:           len(recommendations),
	})
}
