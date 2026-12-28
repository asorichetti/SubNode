import axios from 'axios'

const API_URL = '/api'

interface User {
  id: string
  username: string
  email: string
  role: 'admin' | 'moderator' | 'member'
  created_at: string
}

interface AuthResponse {
  token: string
  user: User
}

interface LoginRequest {
  username: string
  password: string
}

interface RegisterRequest {
  username: string
  email: string
  password: string
  code: string
}

// post reports the server's error message instead of axios's status code text
async function post<T>(path: string, data: unknown): Promise<T> {
  try {
    const response = await axios.post(`${API_URL}${path}`, data)
    return response.data
  } catch (error) {
    if (axios.isAxiosError(error)) {
      throw new Error(error.response?.data?.error || 'Network error')
    }
    throw error
  }
}

class AuthService {
  // Called when the server no longer accepts the session
  onExpired: () => void = () => {}

  getToken(): string | null {
    return localStorage.getItem('token')
  }

  setToken(token: string): void {
    localStorage.setItem('token', token)
  }

  removeToken(): void {
    localStorage.removeItem('token')
  }

  getApi() {
    const token = this.getToken()
    const api = axios.create({
      baseURL: API_URL,
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    })
    api.interceptors.response.use(undefined, (error) => {
      // Not if the user signed in again while this request was running
      if (token && axios.isAxiosError(error) && error.response?.status === 401 && token === this.getToken()) {
        this.removeToken()
        this.onExpired()
      }
      return Promise.reject(error)
    })
    return api
  }

  async login(data: LoginRequest): Promise<AuthResponse> {
    const response = await post<AuthResponse>('/auth/login', data)
    this.setToken(response.token)
    return response
  }

  async register(data: RegisterRequest): Promise<AuthResponse> {
    const response = await post<AuthResponse>('/auth/register', data)
    this.setToken(response.token)
    return response
  }

  async getCurrentUser(): Promise<User> {
    const api = this.getApi()
    const response = await api.get('/auth/me')
    return response.data
  }

  logout(): void {
    this.removeToken()
  }

  isAuthenticated(): boolean {
    return !!this.getToken()
  }
}

export const authService = new AuthService()
