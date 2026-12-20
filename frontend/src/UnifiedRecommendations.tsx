import { useEffect, useState } from 'react'
import { fetchUnifiedRecommendations, type RankedCandidate } from './api'
import { FeedbackButtons } from './FeedbackButtons'

export function UnifiedRecommendations() {
  const [candidates, setCandidates] = useState<RankedCandidate[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    fetchUnifiedRecommendations()
      .then(setCandidates)
      .catch((e: Error) => setError(e.message))
  }, [])

  return (
    <section>
      <h2>統合ランキング</h2>
      <p className="section-note">
        復習候補・新規開拓候補・協調フィルタリングの候補を、AC確率予測モデルのスコアでまとめて並び替え（実験的機能）
      </p>
      {error && <p className="error">エラー: {error}</p>}
      {!error && !candidates && <p>読み込み中...</p>}
      {candidates && candidates.length === 0 && <p>推薦できる問題が見つかりませんでした。</p>}
      {candidates && candidates.length > 0 && (
        <ul className="problem-list">
          {candidates.map((candidate) => (
            <li key={candidate.problemId} className="problem-card">
              <a
                href={`https://atcoder.jp/contests/${candidate.problemId.split('_')[0]}/tasks/${candidate.problemId}`}
                target="_blank"
                rel="noreferrer"
              >
                {candidate.problemId}
              </a>
              <span className="tags">
                {candidate.source.map((s) => (
                  <span key={s} className="tag-badge">
                    {s}
                  </span>
                ))}
              </span>
              <span className="section-note" style={{ margin: 0 }}>
                score: {candidate.score.toFixed(3)}
              </span>
              <FeedbackButtons problemId={candidate.problemId} source="unified" />
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
