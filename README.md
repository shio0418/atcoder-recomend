# atcoder_recomend

AtCoderの提出履歴を蓄積し、問題ごとのタグや忘却曲線に基づいて次に解くべき問題を推薦するwebアプリ
協調フィルタリング・embedding検索などを組み合わせてみた

デモリンク：https://atcoder-recommend.shio0418.dev/

## 構成

```
atcoder_recomend/
├── backend/                    # Go
│   ├── cmd/
│   │   ├── api/                 # HTTP APIサーバー（フロントから叩かれる本体）
│   │   ├── server/              # AtCoder提出履歴・問題データの同期
│   │   ├── classify/            # LLMによる分野分類バッチ
│   │   ├── embed/               # 問題文のembedding生成バッチ
│   │   ├── recommend/           # 推薦ロジック動作確認用CLI
│   │   ├── collection_cf_data/  # 協調フィルタリング用の他ユーザーデータ収集
│   │   └── migrate/             # DBマイグレーション（goose）
│   ├── internal/
│   ├── migration/               # gooseマイグレーションファイル
│   └── go.mod
├── ml_service/                  # Python（gRPCサービス）
│   ├── server.py                # embedding検索サービス
│   ├── cf_server.py             # 協調フィルタリングサービス
│   ├── train_cf.py / hybrid_cf.py
│   ├── evaluate_cf.py / evaluate_search.py  # 評価スクリプト（MLflow記録）
│   └── requirements.txt
├── frontend/                    # React / TypeScript / Vite
├── infra/terraform/              # VPS（Vultr）+ DNS/TLS（Cloudflare）のIaC
├── docker-compose.yml            # ローカル開発用
└── docker-compose.prod.yml       # 本番（VPS）用
```

## 技術スタック

- **バックエンド**: Go / Echo / pgx / gRPC
- **ML・データ処理**: Python / gRPC / sentence-transformers（multilingual-e5-small）/ scikit-learn / pandas / MLflow / Gemini API（google-genai）
- **フロントエンド**: React / TypeScript / Vite
- **データベース**: PostgreSQL + pgvector
- **インフラ**: Docker / Docker Compose / Terraform / Vultr（VPS）/ Cloudflare（DNS・TLS）

## 技術的判断など
- 忘却曲線は、[kenkooooさん](https://github.com/kenkoooo/AtCoderProblems/issues/532)の数式を参考に自分で調整できるようにしました
- 協調フィルタリングについて、精度が安定していませんが実験的機能として追加しています
    - [こちらの記事](https://sucrose.hatenablog.com/entry/2014/04/26/000334)を参考に、多くのユーザーに説かれている問題ほどスコアが低くなるように調整しました
- 文章による問題検索については、geminiによるLLM-as-Judgeで精度を調べてみたところ、タグベースのものより精度が低くなるという結果でした
- AC確率予測モデル（タグ別習熟度・難易度から、その問題を解けるかを予測）を試作したところ、AUCは0.614とランダムより優位な一方、LogLossは「常に正例率を予測するだけ」のbaselineに負ける結果になりました
    - 原因は、学習データの負例（他ユーザーが「解いていない」問題＝ランダムサンプリング）と、評価データの負例（自分が「挑戦したが解けなかった」問題）で、同じ"解けない"でも意味が異なっていたこと（学習時と評価時の分布のズレ）
    - このため、このモデルの予測値は絶対確率としての較正は崩れていますが、AUCが示す通り相対的な順位付けの能力はあるため、既存の推薦手法を統合する際は「確率の絶対値」ではなく「候補の並び替えスコア」として使う方針にしています

## 現在進行中のこと
- `recommendation_feedback`で明示的なフィードバックを収集しようとしています（評価データでの負例を学習データでの負例に少しでも近づけるため）
- AC確率予測モデルを作成し、統合ランキング化を行おうとしています
- ドリフト検知を行い、最新数件で再学習を行う

## セットアップ

```bash
# 1. DBを起動
docker compose up -d db

# 2. バックエンド（Go）
cd backend
go run ./cmd/migrate   # マイグレーション適用
go run ./cmd/server    # AtCoderからデータ同期
go run ./cmd/classify  # 分野分類バッチ
go run ./cmd/embed     # embedding生成バッチ

# 3. MLサービス（Python、別タブで2つ起動）
cd ml_service
source venv/bin/activate
python server.py       # embedding検索サービス（:5051）
python cf_server.py    # 協調フィルタリングサービス（:50052）

# 4. APIサーバー（別タブ）
cd backend
go run ./cmd/api       # :8080

# 5. フロントエンド（別タブ）
cd frontend
npm install
npm run dev            # :5173
```

`backend/.env`に`DATABASE_URL`・`GEMINI_API_KEY`（分野分類用）が必要。
`ml_service/.env`に`DATABASE_URL`・`GEMINI_API_KEY`（検索評価用）が必要。
