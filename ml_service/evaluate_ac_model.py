import pandas as pd
from dotenv import load_dotenv
import psycopg2
import os
from train_ac_model import (
    build_training_data,
    train_model,
    compute_all_mastery,
    load_difficulty,
    relevant_mastery_excluding
)
from hybrid_cf import load_problem_tags
import numpy as np
from sklearn.metrics import roc_auc_score, log_loss

def load_eval_examples(conn, limit=50):
    return pd.read_sql("""
        SELECT problem_id,
            CASE WHEN bool_or(result = 'AC') THEN 1 ELSE 0 END AS label
        FROM submissions
        GROUP BY problem_id
        ORDER BY MAX(submitted_at) DESC
        LIMIT %(limit)s
    """, conn, params={"limit":limit})

def build_eval_data(conn, all_mastery, problem_tags, difficulty_map, user_handle="uwaaaaaaa"):
    eval_df = load_eval_examples(conn)
    features = []
    labels = []

    for _, row in eval_df.iterrows():
        tags = problem_tags.get(row["problem_id"], [])
        difficulty = difficulty_map.get(row["problem_id"])
        if pd.isna(difficulty):
            continue
        relevant = relevant_mastery_excluding(all_mastery, user_handle, tags, row["label"]==1)
        features.append((relevant, difficulty))
        labels.append(row["label"])
    X = pd.DataFrame(features, columns=["relevant_mastery", "difficulty"])
    y = pd.Series(labels)
    return X, y

def evaluate_model(model, X_eval, y_eval):
    probs = model.predict_proba(X_eval)[:, 1]
    return roc_auc_score(y_eval, probs), log_loss(y_eval, probs)

def evaluate_baseline(y_eval):
    base_rate = y_eval.mean()
    baseline_probs = np.full(len(y_eval), base_rate)
    loss = log_loss(y_eval, baseline_probs)
    return base_rate, loss

if __name__ == "__main__":
    import mlflow
    load_dotenv()
    conn = psycopg2.connect(os.environ["DATABASE_URL"])

    # 1. 学習
    X_train, y_train = build_training_data(conn, None)
    model = train_model(X_train, y_train)

    # 2. 評価用の特徴量を作る(学習時と同じ参照テーブルを使い回す)
    all_mastery = compute_all_mastery(conn)
    problem_tags = load_problem_tags(conn)
    difficulty_map = load_difficulty(conn)
    X_eval, y_eval = build_eval_data(conn, all_mastery, problem_tags, difficulty_map)

    # 3. 評価
    auc, loss = evaluate_model(model, X_eval, y_eval)
    base_rate, baseline_loss = evaluate_baseline(y_eval)
    print(f"正例率: {base_rate:.3f}")
    print(f"Baseline LogLoss: {baseline_loss:.3f}")


    with mlflow.start_run(run_name="ac_model_eval"):
        mlflow.log_param("n_train", len(X_train))
        mlflow.log_param("n_eval", len(X_eval))
        mlflow.log_metric("auc", auc)
        mlflow.log_metric("log_loss", loss)
        mlflow.log_param("eval_positive_rate", base_rate)
        mlflow.log_metric("baseline_log_loss", baseline_loss)

        print(f"AUC: {auc:.3f}, LogLoss: {loss:.3f}")

    conn.close()