import { useEffect, useState } from 'react'
import { fetchManualFilter, fetchTags, type Problem } from './api'
import { difficultyColor } from './difficultyColor'
import { FeedbackButtons } from './FeedbackButtons'

export function ManualFilter() {
  const [allTags, setAllTags] = useState<string[]>([])
  const [selectedTags, setSelectedTags] = useState<string[]>([])
  const [difficultyMin, setDifficultyMin] = useState('')
  const [difficultyMax, setDifficultyMax] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [results, setResults] = useState<Problem[] | null>(null)

  useEffect(() => {
    fetchTags()
      .then(setAllTags)
      .catch((e: Error) => setError(e.message))
  }, [])

  const toggleTag = (tag: string) => {
    setSelectedTags((prev) =>
      prev.includes(tag) ? prev.filter((t) => t !== tag) : [...prev, tag],
    )
  }

  const handleSearch = (e: React.FormEvent) => {
    e.preventDefault()
    if (selectedTags.length === 0) {
      return
    }
    setLoading(true)
    setError(null)
    fetchManualFilter({
      tags: selectedTags,
      difficultyMin: difficultyMin === '' ? undefined : Number(difficultyMin),
      difficultyMax: difficultyMax === '' ? undefined : Number(difficultyMax),
    })
      .then(setResults)
      .catch((e: Error) => setError(e.message))
      .finally(() => setLoading(false))
  }

  return (
    <section>
      <h2>手動フィルタ(ルールベース)</h2>
      <p className="section-note">
        自分で苦手タグと難易度帯を指定して、統合ランキングと見比べるための機能
      </p>
      <form onSubmit={handleSearch}>
        <div className="tags" style={{ marginBottom: '0.6rem' }}>
          {allTags.map((tag) => (
            <label key={tag} className="tag-badge" style={{ cursor: 'pointer' }}>
              <input
                type="checkbox"
                checked={selectedTags.includes(tag)}
                onChange={() => toggleTag(tag)}
                style={{ marginRight: '0.3rem' }}
              />
              {tag}
            </label>
          ))}
        </div>
        <div className="search-form">
          <input
            type="number"
            placeholder="難易度 下限"
            value={difficultyMin}
            onChange={(e) => setDifficultyMin(e.target.value)}
          />
          <input
            type="number"
            placeholder="難易度 上限"
            value={difficultyMax}
            onChange={(e) => setDifficultyMax(e.target.value)}
          />
          <button type="submit" disabled={loading || selectedTags.length === 0}>
            {loading ? '検索中...' : '検索'}
          </button>
        </div>
      </form>

      {error && <p className="error">エラー: {error}</p>}
      {results && results.length === 0 && <p>見つかりませんでした。</p>}
      {results && results.length > 0 && (
        <ul className="problem-list">
          {results.map((p) => (
            <li key={p.problemId} className="problem-card">
              <a
                href={`https://atcoder.jp/contests/${p.contestId}/tasks/${p.problemId}`}
                target="_blank"
                rel="noreferrer"
              >
                {p.title}
              </a>
              <span
                className="difficulty-badge"
                style={{ backgroundColor: difficultyColor(p.difficulty) }}
              >
                {p.difficulty ?? '不明'}
              </span>
              <span className="tags">
                {p.tags.map((tag) => (
                  <span key={tag} className="tag-badge">
                    {tag}
                  </span>
                ))}
              </span>
              <FeedbackButtons problemId={p.problemId} source="manual" />
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
