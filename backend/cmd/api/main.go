package main

import (
	"atcoder-recomend/internal/ac"
	"atcoder-recomend/internal/cf"
	"atcoder-recomend/internal/classifier"
	"atcoder-recomend/internal/client"
	"atcoder-recomend/internal/embedding"
	"atcoder-recomend/internal/model"
	"atcoder-recomend/internal/recommend"
	"atcoder-recomend/internal/repository"
	"cmp"
	"context"
	"log"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/pgvector/pgvector-go"
)

type recommendResponse struct {
	Review []model.SolvedProblem `json:"review"`
	New    []model.Problem       `json:"new"`
}

type RankedCandidate struct {
	ProblemID string  `json:"problemId"`
	Source    []string  `json:"source"`
	Score     float32 `json:"score"`
}

const (
	defaultBaseInterval     = 5.0
	defaultGrowthRate       = 2.0
	defaultDifficultyWeight = 1000.0
	defaultOverdueCap       = 90.0
)

func parseFloatParam(c echo.Context, name string, def float64) float64 {
	v, err := strconv.ParseFloat(c.QueryParam(name), 64)
	if err != nil || v == 0 {
		return def
	}
	return v
}

func buildCandidates(ctx context.Context, conn repository.DBTX, rating int, baseInterval, growthRate, difficultyWeight, overdueCap float64) ([]model.SolvedProblem, []model.Problem, error) {
	tagStats, err := repository.GetTagStats(ctx, conn)
	if err != nil {
		return nil, nil, err
	}
	solvedProblems, err := repository.GetSolvedProblems(ctx, conn)
	if err != nil {
		return nil, nil, err
	}
	candidates, err := repository.ListCandidateProblems(ctx, conn)
	if err != nil {
		return nil, nil, err
	}
	reviewCandidates := recommend.ReviewCandidates(solvedProblems, time.Now(), baseInterval, growthRate, difficultyWeight, overdueCap)
	newCandidates := recommend.NewCandidates(tagStats, rating, candidates)
	return reviewCandidates, newCandidates, nil
}

func buildRankedRecommendations(ctx context.Context, conn repository.DBTX, userHandle string, rating int, baseInterval, growthRate, difficultyWeight, overdueCap float64) ([]RankedCandidate, error) {
	reviewCandidates, newCandidates, err := buildCandidates(ctx, conn, rating, baseInterval, growthRate, difficultyWeight, overdueCap)
	if err != nil {
		return nil, err
	}
	cfIDs, err := cf.Recommend(ctx, userHandle, 10)
	if err != nil {
		log.Printf("cf推薦取得失敗、スキップして続行: %v", err)
		cfIDs = nil
	}

	sourcesByID := make(map[string][]string)
	for _, p := range reviewCandidates {
		sourcesByID[p.ProblemID] = append(sourcesByID[p.ProblemID], "review")
	}
	for _, p := range newCandidates {
		sourcesByID[p.ProblemID] = append(sourcesByID[p.ProblemID], "new")
	}
	for _, id := range cfIDs {
		sourcesByID[id] = append(sourcesByID[id], "cf")
	}

	var problemIDs []string
	for id := range sourcesByID {
		problemIDs = append(problemIDs, id)
	}

	scores, err := ac.ScoreProblems(ctx, userHandle, problemIDs)
	if err != nil {
		return nil, err
	}
	var ranked []RankedCandidate
	for id, sources := range sourcesByID {
		ranked = append(ranked, RankedCandidate{
			ProblemID: id,
			Source: sources,
			Score: scores[id],
		})
	}

	slices.SortFunc(ranked, func(a, b RankedCandidate) int {
		return cmp.Compare(b.Score, a.Score)
	})

	n := len(ranked)
	mid := n / 2
	if n == 0 {
		return []RankedCandidate{}, nil
	}
	var median float32
	if n%2 == 1 {
		median = ranked[mid].Score
	} else {
		median = (ranked[mid-1].Score + ranked[mid].Score) / 2.0
	}
	slices.SortFunc(ranked, func(a, b RankedCandidate) int {
		return cmp.Compare(math.Abs(float64(a.Score - median)), math.Abs(float64(b.Score - median)))
	})
	return ranked[:min(10, len(ranked))], nil
}

func recommendHandler(conn repository.DBTX) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		rating, err := client.FetchRating("uwaaaaaaa")
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "rating取得失敗: " + err.Error()})
		}
		baseInterval := parseFloatParam(c, "base_interval", defaultBaseInterval)
		growthRate := parseFloatParam(c, "growth_rate", defaultGrowthRate)
		difficultyWeight := parseFloatParam(c, "difficulty_weight", defaultDifficultyWeight)
		overdueCap := parseFloatParam(c, "overdue_cap", defaultOverdueCap)

		reviewCandidates, newCandidates, err := buildCandidates(ctx, conn, rating, baseInterval, growthRate, difficultyWeight, overdueCap)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "候補取得失敗: " + err.Error()})
		}
		return c.JSON(http.StatusOK, recommendResponse{
			Review: reviewCandidates,
			New:    newCandidates,
		})
	}
}

func similarHandler(conn repository.DBTX) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		problemID := c.QueryParam("problem_id")
		if problemID == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "problem_id is required"})
		}

		similar, err := repository.FindSimilarProblems(ctx, conn, problemID, 5)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "類似問題取得失敗"})
		}
		return c.JSON(http.StatusOK, similar)
	}
}

func similarByTagHandler(conn repository.DBTX) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		problemID := c.QueryParam("problem_id")
		if problemID == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "problem_id is required"})
		}

		similar, err := repository.FindSimilarProblemsByTag(ctx, conn, problemID, 5)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "タグによる類似問題取得失敗"})
		}
		return c.JSON(http.StatusOK, similar)
	}
}

func searchProblemHandler(conn repository.DBTX) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		query := c.QueryParam("q")
		if query == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "q is required"})
		}
		var difficultyMin, difficultyMax *int

		if v := c.QueryParam("difficulty_min"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "difficulty_minは整数で指定してください"})
			}
			difficultyMin = &n
		}
		if v := c.QueryParam("difficulty_max"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "difficulty_maxは整数で指定してください"})
			}
			difficultyMax = &n
		}

		embedResp, err := embedding.EmbedBatch(ctx, map[string]string{"query": "query " + query})
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "クエリの埋め込みに失敗"})
		}

		queryVector := pgvector.NewVector(embedResp["query"].Values)

		results, err := repository.SearchProblemsByEmbedding(ctx, conn, queryVector, difficultyMin, difficultyMax, 5)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "テキストによる検索に失敗"})
		}
		return c.JSON(http.StatusOK, results)
	}
}

func tagsHandler() echo.HandlerFunc {
	return func(c echo.Context) error {
		return c.JSON(http.StatusOK, classifier.TagCandidates)
	}
}

func manualFilterHandler(conn repository.DBTX) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		tags := c.QueryParams()["tags"]

		var difficultyMin, difficultyMax *int
		if v := c.QueryParam("difficulty_min"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "difficulty_minは整数で指定してください"})
			}
			difficultyMin = &n
		}
		if v := c.QueryParam("difficulty_max"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "difficulty_maxは整数で指定してください"})
			}
			difficultyMax = &n
		}

		problems, err := repository.ListCandidateProblemsByFilter(ctx, conn, tags, difficultyMin, difficultyMax)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "候補取得失敗: " + err.Error()})
		}
		return c.JSON(http.StatusOK, problems)
	}
}

func cfRecommendHandler(conn repository.DBTX) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		problemIDs, err := cf.Recommend(ctx, "uwaaaaaaa", 10)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "CF推薦取得失敗"})
		}
		return c.JSON(http.StatusOK, problemIDs)
	}
}

func healthzHandler(pool *pgxpool.Pool) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx, cancel := context.WithTimeout(c.Request().Context(), 3*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "db unreachable"})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	}
}

func feedbackHandler(conn repository.DBTX) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		var req struct {
			ProblemID string `json:"problemId"`
			Source    string `json:"source"`
			Feedback  string `json:"feedback"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "リクエストが不正です"})
		}
		if req.Feedback != "too_easy" && req.Feedback != "just_right" && req.Feedback != "too_hard" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "feedbackの値が不正です"})
		}
		if err := repository.InsertRecommendationFeedback(ctx, conn, req.ProblemID, req.Source, req.Feedback); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "フィードバック記録失敗: " + err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	}
}

func acScoreHandler(conn repository.DBTX) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		rating, err := client.FetchRating("uwaaaaaaa")
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "rating取得失敗: " + err.Error()})
		}
		
		baseInterval := parseFloatParam(c, "base_interval", defaultBaseInterval)
		growthRate := parseFloatParam(c, "growth_rate", defaultGrowthRate)
		difficultyWeight := parseFloatParam(c, "difficulty_weight", defaultDifficultyWeight)
		overdueCap := parseFloatParam(c, "overdue_cap", defaultOverdueCap)

		ranked, err := buildRankedRecommendations(ctx, conn, "uwaaaaaaa", rating, baseInterval, growthRate, difficultyWeight, overdueCap)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "統合推薦取得失敗: " + err.Error()})
		}
		return c.JSON(http.StatusOK, ranked)
	}
}

func main() {
	_ = godotenv.Load()
	ctx := context.Background()
	pool, err := repository.ConnectPool(ctx)
	if err != nil {
		log.Fatalf("DB接続失敗: %v", err)
	}
	defer pool.Close()

	e := echo.New()
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: []string{"http://localhost:5173", "http://localhost:5174"},
	}))

	e.GET("/api/recommend", recommendHandler(pool))
	e.GET("/api/similar", similarHandler(pool))
	e.GET("/api/similarByTag", similarByTagHandler(pool))
	e.GET("/api/search", searchProblemHandler(pool))
	e.GET("/api/cfRecommend", cfRecommendHandler(pool))
	e.POST("/api/feedback", feedbackHandler(pool))
	e.GET("/healthz", healthzHandler(pool))
	e.GET("/api/unifiedRecommend", acScoreHandler(pool))
	e.GET("/api/tags", tagsHandler())
	e.GET("/api/manualFilter", manualFilterHandler(pool))
	e.Logger.Fatal(e.Start(":8080"))
}
