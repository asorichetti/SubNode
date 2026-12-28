import React from 'react'
import { BrowserRouter as Router, Routes, Route, Navigate, useLocation } from 'react-router-dom'
import { AuthProvider, useAuth } from './context/AuthContext'
import { ToastProvider } from './components/Toast'
import Header from './components/Header'
import Home from './pages/Home'
import Login from './pages/Login'
import Register from './pages/Register'
import NodePage from './pages/NodePage'
import PostPage from './pages/PostPage'
import NewPost from './pages/NewPost'
import Dashboard from './pages/Dashboard'
import NotFound from './pages/NotFound'
import BrokenPage from './pages/BrokenPage'
import ErrorBoundary from './components/ErrorBoundary'

const ProtectedRoute: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { isAuthenticated, isLoading } = useAuth()
  const { pathname } = useLocation()
  if (isLoading) return null // a reload hasn't restored the session yet
  return isAuthenticated ? <>{children}</> : <Navigate to="/login" replace state={{ from: pathname }} />
}

const AppRoutes: React.FC = () => {
  // As a key, this gives each node and post a new page. Otherwise a late answer
  // for the previous one could end up in it.
  const { pathname } = useLocation()
  return (
    <Routes>
      <Route path="/" element={<Home />} />
      <Route path="/login" element={<Login />} />
      <Route path="/register" element={<Register />} />
      <Route path="/node/:slug" element={<NodePage key={pathname} />} />
      <Route path="/node/:slug/new-post" element={
        <ProtectedRoute>
          <NewPost />
        </ProtectedRoute>
      } />
      <Route path="/post/:id" element={<PostPage key={pathname} />} />
      <Route path="/dashboard" element={
        <ProtectedRoute>
          <Dashboard />
        </ProtectedRoute>
      } />
      <Route path="/broken" element={<BrokenPage />} />
      <Route path="*" element={<NotFound />} />
    </Routes>
  )
}

const App: React.FC = () => {
  return (
    <ToastProvider>
      <AuthProvider>
        <ErrorBoundary>
          <Router>
            <div className="min-h-screen bg-[#0f1419]">
              <Header />
              <main data-testid="page-content" className="container mx-auto px-4 py-6 max-w-6xl">
                <AppRoutes />
              </main>
            </div>
          </Router>
        </ErrorBoundary>
      </AuthProvider>
    </ToastProvider>
  )
}

export default App
