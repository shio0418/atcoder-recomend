package ac

import (
	acpb "atcoder-recomend/internal/pb/ac/v1"
	"context"
	"fmt"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func ScoreProblems(ctx context.Context, userHandle string, problemID []string) (map[string]float32, error) {
	addr := os.Getenv("AC_SERVICE_ADDR")
	if addr == "" {
		addr = "localhost:50053"
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("接続失敗: %w", err)
	}
	defer conn.Close()

	client := acpb.NewACServiceClient(conn)
	response, err := client.ScoreProblems(ctx, &acpb.ScoreRequest{
		UserHandle: userHandle,
		ProblemId: problemID,
	})
	if err != nil {
		return nil, fmt.Errorf("推薦結果の取得失敗: %w", err)
	}
	return response.Scores, nil
}
