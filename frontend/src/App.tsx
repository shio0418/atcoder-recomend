import { useEffect, useState } from 'react'
import { fetchRecommendations, type RecommendResponse, type ReviewParams } from './api'
import { ReviewList } from './ReviewList'
import { ReviewSettings } from './ReviewSettings'
import { NewCandidateList } from './NewCandidateList'
import { SearchSection } from './SearchSection'
import { CFRecommendations } from './CFRecommendations'
import { UnifiedRecommendations } from './UnifiedRecommendations'
import { ManualFilter } from './ManualFilter'
import './App.css'

function App() {
  const [page, setPage] = useState<'home' | 'compare'>('home')
  const [data, setData] = useState<RecommendResponse | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)

  const loadRecommendations = (params: ReviewParams = {}) => {
    setLoading(true)
    setError(null)
    fetchRecommendations(params)
      .then(setData)
      .catch((e: Error) => setError(e.message))
      .finally(() => setLoading(false))
  }

  useEffect(() => {
    loadRecommendations()
  }, [])

  if (!data && loading) {
    return <p>読み込み中...</p>
  }

  if (!data && error) {
    return <p className="error">エラー: {error}</p>
  }

  if (!data) {
    return null
  }

  return (
    <main>
      <h1>AtCoder問題推薦</h1>

      <nav className="page-tabs">
        <button
          type="button"
          onClick={() => setPage('home')}
          disabled={page === 'home'}
        >
          ホーム
        </button>
        <button
          type="button"
          onClick={() => setPage('compare')}
          disabled={page === 'compare'}
        >
          統合ランキングと比較
        </button>
      </nav>

      {page === 'home' && (
        <>
          <UnifiedRecommendations />

          <section>
            <h2>復習候補</h2>
            <ReviewSettings onApply={loadRecommendations} loading={loading} />
            {error && <p className="error">エラー: {error}</p>}
            <ReviewList problems={data.review} />
          </section>

          <section>
            <h2>新規開拓候補</h2>
            <NewCandidateList problems={data.new} />
          </section>

          <SearchSection />

          <CFRecommendations />
        </>
      )}

      {page === 'compare' && (
        <>
          <UnifiedRecommendations />
          <ManualFilter />
        </>
      )}
    </main>
  )
}

export default App
