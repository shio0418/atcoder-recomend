import grpc
from ac.v1 import ac_pb2, ac_pb2_grpc
from concurrent import futures
import psycopg2
import os
from dotenv import load_dotenv
from hybrid_cf import load_problem_tags
import pandas as pd
from train_ac_model import (
    build_training_data,
    train_model,
    compute_all_mastery,
    load_difficulty,
    relevant_mastery_excluding,
)
class ACServicer(ac_pb2_grpc.ACServiceServicer):
    def __init__(self, model, all_mastery, problem_tags, difficulty_map):
        self.model = model
        self.all_mastery = all_mastery
        self.problem_tags = problem_tags
        self.difficulty_map = difficulty_map

    def ScoreProblems(self, request, context):
        scores = {}
        for problem_id in request.problem_id:
            difficulty = self.difficulty_map.get(problem_id)
            if pd.isna(difficulty):
                continue
            tags = self.problem_tags.get(problem_id, [])
            relevant = relevant_mastery_excluding(self.all_mastery, request.user_handle, tags, False)
            prob = self.model.predict_proba([[relevant, difficulty]])[0][1]
            scores[problem_id] = prob
        return ac_pb2.ScoreResponse(scores=scores)

def serve():
    load_dotenv()
    conn = psycopg2.connect(os.environ["DATABASE_URL"])
    X, y = build_training_data(conn)
    model = train_model(X, y)
    difficulty_map = load_difficulty(conn)
    all_mastery = compute_all_mastery(conn)
    problem_tags = load_problem_tags(conn)

    conn.close()
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=4))
    ac_pb2_grpc.add_ACServiceServicer_to_server(
        ACServicer(model, all_mastery, problem_tags, difficulty_map), server
    )
    server.add_insecure_port('[::]:50053')
    server.start()
    server.wait_for_termination()

if __name__ == "__main__":
    serve()