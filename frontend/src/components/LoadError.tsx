import React from 'react'

const LoadError: React.FC<{ message: string }> = ({ message }) => (
  <div data-testid="common-error" role="alert" className="text-center py-12">
    <h2 className="text-2xl font-bold text-red-400 mb-2">Couldn't load this page</h2>
    <p className="text-[#8b929a]">{message}</p>
    <button onClick={() => window.location.reload()} className="mt-4 text-orange-400 hover:text-orange-300">
      Try again
    </button>
  </div>
)

export default LoadError
