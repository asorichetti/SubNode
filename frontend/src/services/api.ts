import axios from 'axios'
import { authService } from './auth'

// Custom error class for API errors
export class ApiError extends Error {
  status: number
  details?: string

  constructor(message: string, status: number, details?: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.details = details
  }
}

export interface Node {
  id: string
  name: string
  slug: string
  description: string
  rules: string
  host_id: string
  created_at: string
  updated_at: string
}

export interface Post {
  id: string
  node_id: string
  node_slug: string
  author_id: string
  title: string
  body: string
  url?: string
  vote_count: number
  author: {
    id: string
    username: string
    role: string
  }
  tags: string[]
  created_at: string
  updated_at: string
}

export interface InviteCode {
  id: string
  code: string
  max_uses: number
  uses: number
  expires_at?: string
  role: string
  created_at: string
}

export const POSTS_PER_PAGE = 20

class ApiService {
  private getApi() {
    return authService.getApi()
  }

  private async request<T>(fn: () => Promise<any>): Promise<T> {
    try {
      const response = await fn()
      return response.data
    } catch (error) {
      if (axios.isAxiosError(error) && error.response) {
        const status = error.response.status
        const message = error.response.data?.error || 'Request failed'
        throw new ApiError(message, status, error.response.data?.details)
      }
      throw new ApiError('Network error', 500)
    }
  }

  // Nodes
  async getNodes(): Promise<Node[]> {
    return this.request<Node[]>(() => this.getApi().get('/nodes'))
  }

  async getNode(slug: string): Promise<Node> {
    return this.request<Node>(() => this.getApi().get(`/nodes/${encodeURIComponent(slug)}`))
  }

  async createNode(data: { name: string; description?: string; rules?: string }): Promise<Node> {
    return this.request<Node>(() => this.getApi().post('/nodes', data))
  }

  // Posts
  async getPosts(slug: string, page = 1, limit = POSTS_PER_PAGE): Promise<Post[]> {
    return this.request<Post[]>(() => this.getApi().get(`/nodes/${encodeURIComponent(slug)}/posts?page=${page}&limit=${limit}`))
  }

  async getPost(id: string): Promise<Post> {
    return this.request<Post>(() => this.getApi().get(`/posts/${encodeURIComponent(id)}`))
  }

  async createPost(slug: string, data: { title: string; body?: string; url?: string; tags?: string[] }): Promise<Post> {
    return this.request<Post>(() => this.getApi().post(`/nodes/${encodeURIComponent(slug)}/posts`, data))
  }

  // Repeating a vote removes it
  async votePost(id: string, vote: 'up' | 'down'): Promise<{ vote_count: number }> {
    return this.request<{ vote_count: number }>(() => this.getApi().post(`/posts/${encodeURIComponent(id)}/vote`, { vote }))
  }

  // Invites
  async createInvite(data: { max_uses?: number; expires?: string; role?: string }): Promise<InviteCode> {
    return this.request<InviteCode>(() => this.getApi().post('/invites', data))
  }

  async getInvites(): Promise<InviteCode[]> {
    return this.request<InviteCode[]>(() => this.getApi().get('/invites'))
  }

  async revokeInvite(id: string): Promise<void> {
    return this.request<void>(() => this.getApi().delete(`/invites/${encodeURIComponent(id)}`))
  }
}

export const apiService = new ApiService()
