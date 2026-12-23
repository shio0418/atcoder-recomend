import gokart
import luigi
from train_ac_model import build_training_data, train_model
from evaluate_ac_model import load_eval_examples, evaluate_model, compute_all_mastery, load_problem_tags, load_difficulty, build_eval_data
import psycopg2
import os
import datetime

class BuildTrainingData(gokart.TaskOnKart):
    seed = luigi.IntParameter(default=42)
    run_date = luigi.Parameter()

    def run(self):
        conn = psycopg2.connect(os.environ["DATABASE_URL"])
        X, y = build_training_data(conn, seed=self.seed)
        self.dump((X, y))

class TrainModel(gokart.TaskOnKart):
    seed = luigi.IntParameter(default=42)
    run_date = luigi.Parameter()

    def requires(self):
        return BuildTrainingData(seed=self.seed)

    def run(self):
        X, y = self.load()
        model = train_model(X, y)
        self.dump(model)

class LoadEvalWindow(gokart.TaskOnKart):
    window_size = luigi.IntParameter(default=50)
    run_date = luigi.Parameter()

    def run(self):
        conn = psycopg2.connect(os.environ["DATABASE_URL"])
        all_mastery = compute_all_mastery(conn)
        problem_tags = load_problem_tags(conn)
        difficulty_map = load_difficulty(conn)
        X_eval, y_eval = build_eval_data(conn, all_mastery, problem_tags, difficulty_map, user_handle="uwaaaaaaa")
        self.dump((X_eval, y_eval))

class EvaluateModel(gokart.TaskOnKart):
    seed = luigi.IntParameter(default=42)
    window_size = luigi.IntParameter(default=50)
    run_date = luigi.Parameter()

    def requires(self):
        return {"model": TrainModel(seed=self.seed), "eval": LoadEvalWindow(window_size=self.window_size)}

    def run(self):
        model = self.load("model")
        X_eval, y_eval = self.load("eval")
        auc, logloss = evaluate_model(model, X_eval, y_eval)
        self.dump({"auc": auc, "logloss": logloss})

class CheckDrift(gokart.TaskOnKart):
    threshold = luigi.FloatParameter(default=0.4)
    run_date = luigi.Parameter()

    def requires(self):
        return EvaluateModel()

    def run(self):
        metrics = self.load()
        self.dump(metrics["logloss"] > self.threshold)

if __name__ == "__main__":
    today = datetime.date.today().isformat()
    drifted = gokart.build(CheckDrift(run_date=today))
    print("DRIFT_DETECTED" if drifted else "OK")
