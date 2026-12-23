import pandas as pd
import random
from hybrid_cf import load_problem_tags

def load_positive_examples(conn):
    # external_solvesから (user_handle, problem_id) を取得
    return  pd.read_sql("SELECT user_handle, problem_id FROM external_solves WHERE user_handle != 'uwaaaaaaa'", conn)

def load_difficulty(conn):
    df = pd.read_sql("SELECT problem_id, difficulty FROM problems", conn)
    return dict(zip(df["problem_id"], df["difficulty"]))

def sample_negative_examples(conn, positive_df, ratio=1.0, seed=42):
    # 各ユーザーについて、解いてない問題をランダムサンプリング
    random.seed(seed)
    cur = conn.cursor()
    cur.execute('SELECT problem_id FROM problems')
    rows = cur.fetchall()
    all_proble_ids = [row[0] for row in rows]
    negatives = []

    for user_handle, group in positive_df.groupby("user_handle"):
        solved = set(group["problem_id"])
        n_negatives = int(len(solved) * ratio)
        candidates = [pid for pid in all_proble_ids if pid not in solved]
        sampled = random.sample(candidates, min(n_negatives, len(candidates)))
        for pid in sampled:
            negatives.append({"user_handle": user_handle, "problem_id": pid})
    return pd.DataFrame(negatives)

def compute_mastery_features(conn, user_handle, exclude_problem_id=None):
    # タグごとのAC率を計算(Goのmastery.goと同じ考え方)
    cur = conn.cursor()
    cur.execute("""
        SELECT problems.tags
        FROM external_solves
        JOIN problems ON external_solves.problem_id = problems.problem_id
        WHERE external_solves.user_handle = %s AND external_solves.problem_id != %s
    """, (user_handle, exclude_problem_id))
    rows = cur.fetchall()
    tag_counts = {}
    for (tags, ) in rows:
        for tag in (tags or []):
            tag_counts[tag] = tag_counts.get(tag, 0) + 1
    return tag_counts

def compute_all_mastery(conn):
    df = pd.read_sql("""
        SELECT external_solves.user_handle, problems.tags
        FROM external_solves
        JOIN problems ON external_solves.problem_id = problems.problem_id
    """, conn)

    user_tag_counts = {}
    for _, row in df.iterrows():
        counts = user_tag_counts.setdefault(row["user_handle"], {})
        tags = row["tags"]
        if not isinstance(tags, list):
            tags = []
        for tag in tags:
            counts[tag] = counts.get(tag, 0) + 1
    return user_tag_counts

def relevant_mastery_excluding(all_mastery, usesr_handle, problem_tags, is_positive):
    user_counts = all_mastery.get(usesr_handle, {})
    if not problem_tags:
        return 0
    scores = []
    for tag in problem_tags:
        count = user_counts.get(tag, 0)
        if is_positive:
            count = max(count - 1, 0)
        scores.append(count)
    return sum(scores) / len(scores)

def relevant_mastery(mastery_dict, problem_tags):
    if not problem_tags:
        return 0
    scores = [mastery_dict.get(tag, 0) for tag in problem_tags]
    return sum(scores) / len(scores)

def build_training_data(conn, seed=42):
    # 正例+負例を結合して、特徴量(習熟度・難易度・タグ)付きのDataFrameを作る
    positive_df = load_positive_examples(conn)
    negative_df = sample_negative_examples(conn, positive_df, ratio=1.0, seed=seed)

    positive_df["label"] = 1
    negative_df["label"] = 0
    all_df = pd.concat([positive_df, negative_df], ignore_index=True)
    problem_tags = load_problem_tags(conn)
    features = []
    labels = []
    difficulty_map = load_difficulty(conn)
    all_mastery = compute_all_mastery(conn)
    for _, row in all_df.iterrows():     
        tags = problem_tags.get(row["problem_id"], [])
        relevant = relevant_mastery_excluding(all_mastery, row["user_handle"], tags, row["label"])
        difficulty = difficulty_map.get(row["problem_id"])
        if pd.isna(difficulty):
            continue
        features.append((relevant, difficulty))
        labels.append(row["label"])


    X = pd.DataFrame(features, columns=["relevant_mastery", "difficulty"])
    y = pd.Series(labels)
    return X, y

def train_model(X, y):
    from sklearn.linear_model import LogisticRegression
    model = LogisticRegression()
    model.fit(X, y)
    return model

if __name__ == "__main__":
    import os
    from dotenv import load_dotenv
    import psycopg2

    load_dotenv()
    conn = psycopg2.connect(os.environ["DATABASE_URL"])

    X, y = build_training_data(conn)
    print(X.shape, y.shape)
    print(X.head())
    model = train_model(X, y)

    sample = X.iloc[[0]]
    pred = model.predict_proba(sample)
    print(pred)
    conn.close()
