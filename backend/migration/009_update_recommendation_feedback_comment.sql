-- +goose Up
COMMENT ON COLUMN recommendation_feedback.feedback IS '''too_easy'' | ''just_right'' | ''too_hard''';

-- +goose Down
COMMENT ON COLUMN recommendation_feedback.feedback IS '''solved'' | ''needed_help''';