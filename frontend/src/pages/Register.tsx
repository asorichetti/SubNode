import React, { useState } from 'react'
import { useAuth } from '../context/AuthContext'
import { useToast } from '../components/Toast'
import { Link, Navigate } from 'react-router-dom'

const Register: React.FC = () => {
  const { register, isAuthenticated } = useAuth()
  const { addToast } = useToast()
  const [username, setUsername] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [isLoading, setIsLoading] = useState(false)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setIsLoading(true)

    try {
      await register(username, email, password, code)
      addToast('Account created successfully!', 'success')
    } catch (err: any) {
      const message = err.message || err.details || 'Registration failed. Please check your invite code.'
      addToast(message, 'error')
    } finally {
      setIsLoading(false)
    }
  }

  if (isAuthenticated) return <Navigate to="/" replace />

  return (
    <div className="max-w-md mx-auto mt-12">
      <div className="bg-[#1a1f2b] rounded-lg p-8 border border-[#373e4a]">
        <h1 className="text-2xl font-bold mb-2 text-center">Join SubNode</h1>
        <p className="text-[#8b929a] text-sm text-center mb-6">
          Enter your invite code to create an account
        </p>

        <form data-testid="auth-register-form" onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label className="block text-sm font-medium text-[#8b929a] mb-1">
              Invite Code
            </label>
            <input
              data-testid="auth-invite-code"
              type="text"
              value={code}
              onChange={(e) => setCode(e.target.value.trim())}
              className="w-full px-4 py-2 bg-[#0f1419] border border-[#373e4a] rounded-lg focus:outline-none focus:ring-2 focus:ring-orange-500 text-[#e7e9ea] font-mono tracking-wider"
              placeholder="1a2b3c4d"
              required
            />
          </div>

          <div>
            <label className="block text-sm font-medium text-[#8b929a] mb-1">
              Username
            </label>
            <input
              data-testid="auth-username"
              type="text"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className="w-full px-4 py-2 bg-[#0f1419] border border-[#373e4a] rounded-lg focus:outline-none focus:ring-2 focus:ring-orange-500 text-[#e7e9ea]"
              minLength={3}
              maxLength={50}
              pattern="[A-Za-z0-9_\-]+"
              title="Letters a-z, digits, _ and -"
              required
            />
          </div>

          <div>
            <label className="block text-sm font-medium text-[#8b929a] mb-1">
              Email
            </label>
            <input
              data-testid="auth-email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="w-full px-4 py-2 bg-[#0f1419] border border-[#373e4a] rounded-lg focus:outline-none focus:ring-2 focus:ring-orange-500 text-[#e7e9ea]"
              required
            />
          </div>

          <div>
            <label className="block text-sm font-medium text-[#8b929a] mb-1">
              Password
            </label>
            <input
              data-testid="auth-password"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full px-4 py-2 bg-[#0f1419] border border-[#373e4a] rounded-lg focus:outline-none focus:ring-2 focus:ring-orange-500 text-[#e7e9ea]"
              minLength={8}
              maxLength={72}
              required
            />
          </div>

          <button
            data-testid="auth-submit"
            type="submit"
            disabled={isLoading}
            className="w-full bg-orange-500 hover:bg-orange-600 disabled:bg-orange-500/50 text-white py-2 rounded-lg font-medium transition-colors"
          >
            {isLoading ? 'Creating account...' : 'Register'}
          </button>
        </form>

        <p className="mt-6 text-center text-[#8b929a]">
          Already have an account?{' '}
          <Link to="/login" className="text-orange-400 hover:text-orange-300">
            Login
          </Link>
        </p>
      </div>
    </div>
  )
}

export default Register
