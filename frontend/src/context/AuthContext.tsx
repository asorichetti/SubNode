import React, { createContext, useContext, useState, useEffect, ReactNode } from 'react'
import { authService } from '../services/auth'

interface User {
  id: string
  username: string
  email: string
  role: 'admin' | 'moderator' | 'member'
  created_at: string
}

interface AuthContextType {
  user: User | null
  isAuthenticated: boolean
  isLoading: boolean
  login: (username: string, password: string) => Promise<void>
  register: (username: string, email: string, password: string, code: string) => Promise<void>
  logout: () => void
}

const AuthContext = createContext<AuthContextType | undefined>(undefined)

export const AuthProvider: React.FC<{ children: ReactNode }> = ({ children }) => {
  const [user, setUser] = useState<User | null>(null)
  const [isLoading, setIsLoading] = useState(true)

  useEffect(() => {
    authService.onExpired = () => setUser(null)

    let latest = 0 // only the latest restore may end the loading state
    const restore = () => {
      const id = ++latest
      setUser(null)
      const token = authService.getToken()
      if (!token) {
        setIsLoading(false)
        return
      }
      setIsLoading(true)
      authService.getCurrentUser()
        // Not if the user signed in meanwhile
        .then(user => { if (authService.getToken() === token) setUser(user) })
        // Nothing to do: if the server rejected the token, onExpired has removed it,
        // and otherwise the session is still good once the server answers again
        .catch(() => {})
        .finally(() => { if (id === latest) setIsLoading(false) })
    }
    restore()

    // Another tab signed in or out. This one uses the same token, so it must not
    // keep showing the previous user. The key is null if everything was cleared.
    const onStorage = (e: StorageEvent) => {
      if (e.key === 'token' || e.key === null) restore()
    }
    window.addEventListener('storage', onStorage)
    return () => window.removeEventListener('storage', onStorage)
  }, [])

  const login = async (username: string, password: string) => {
    const response = await authService.login({ username, password })
    setUser(response.user)
  }

  const register = async (username: string, email: string, password: string, code: string) => {
    const response = await authService.register({ username, email, password, code })
    setUser(response.user)
  }

  const logout = () => {
    authService.removeToken()
    setUser(null)
  }

  return (
    <AuthContext.Provider value={{
      user,
      isAuthenticated: !!user,
      isLoading,
      login,
      register,
      logout,
    }}>
      {children}
    </AuthContext.Provider>
  )
}

export const useAuth = () => {
  const context = useContext(AuthContext)
  if (context === undefined) {
    throw new Error('useAuth must be used within an AuthProvider')
  }
  return context
}
