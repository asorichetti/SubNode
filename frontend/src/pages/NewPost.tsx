import React, { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { apiService } from '../services/api'
import { useAuth } from '../context/AuthContext'
import { useToast } from '../components/Toast'

const inputClass = 'w-full px-4 py-2 bg-[#0f1419] border border-[#373e4a] rounded-lg focus:outline-none focus:ring-2 focus:ring-orange-500 text-[#e7e9ea]'
const labelClass = 'block text-sm font-medium text-[#8b929a] mb-1'

interface Draft {
  title: string
  url: string
  body: string
  tags: string
}

const loadDraft = (key: string): Draft => ({
  title: '', url: '', body: '', tags: '',
  ...JSON.parse(sessionStorage.getItem(key) ?? '{}'),
})

const NewPost: React.FC = () => {
  const { slug = '' } = useParams<{ slug: string }>()
  const navigate = useNavigate()
  const { addToast } = useToast()
  const { user } = useAuth()

  // Saved while typing: if the session expires, this page closes for the login
  const draftKey = `draft:${user?.id}:${slug}`
  const [draft, setDraft] = useState(() => loadDraft(draftKey))
  const { title, url, body, tags } = draft
  const edit = (change: Partial<Draft>) => setDraft(prev => ({ ...prev, ...change }))
  useEffect(() => sessionStorage.setItem(draftKey, JSON.stringify(draft)), [draftKey, draft])
  const [saving, setSaving] = useState(false)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      const post = await apiService.createPost(slug, { title, body, url, tags: tags.split(',') })
      sessionStorage.removeItem(draftKey)
      navigate(`/post/${post.id}`, { replace: true })
    } catch (err: any) {
      addToast(err.message || 'Failed to create post', 'error')
      setSaving(false)
    }
  }

  return (
    <div className="max-w-2xl mx-auto">
      <Link to={`/node/${slug}`} className="inline-block text-orange-400 hover:text-orange-300 mb-4">
        ← Back to Node
      </Link>
      <div className="bg-[#1a1f2b] rounded-lg p-8 border border-[#373e4a]">
        <h1 className="text-2xl font-bold mb-6">New Post</h1>
        <form data-testid="new-post-form" onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label htmlFor="title" className={labelClass}>Title</label>
            <input id="title" data-testid="new-post-title" type="text" value={title}
              onChange={(e) => edit({ title: e.target.value })} className={inputClass} maxLength={300} required />
          </div>
          <div>
            <label htmlFor="url" className={labelClass}>Link (optional)</label>
            <input id="url" type="url" value={url} placeholder="https://"
              onChange={(e) => edit({ url: e.target.value })} className={inputClass} maxLength={500} />
          </div>
          <div>
            <label htmlFor="body" className={labelClass}>Text</label>
            <textarea id="body" data-testid="new-post-body" value={body} rows={8}
              onChange={(e) => edit({ body: e.target.value })} className={inputClass} />
          </div>
          <div>
            <label htmlFor="tags" className={labelClass}>Tags (optional, comma-separated)</label>
            <input id="tags" data-testid="new-post-tags" type="text" value={tags}
              onChange={(e) => edit({ tags: e.target.value })} className={inputClass} />
          </div>
          <button data-testid="new-post-submit" type="submit" disabled={saving}
            className="w-full bg-orange-500 hover:bg-orange-600 disabled:bg-orange-500/50 text-white py-2 rounded-lg font-medium transition-colors">
            {saving ? 'Posting...' : 'Post'}
          </button>
        </form>
      </div>
    </div>
  )
}

export default NewPost
