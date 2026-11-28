"use client"

import { Suspense, useEffect, useState } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { Loader2 } from 'lucide-react'
import { MailServiceAPI } from '@/lib/api'
import { getToken, setToken } from '@/lib/auth'
import { APP_NAME } from '@/lib/brand'
import { Brand } from '@/components/layout/Sidebar'
import { errorMessage } from '@/lib/format'
import { Button } from '@/components/ui/Button'
import { Input } from '@/components/ui/Input'
import { Field, FormMessage } from '@/components/ui/Field'

function LoginForm() {
    const [username, setUsername] = useState('')
    const [password, setPassword] = useState('')
    const [error, setError] = useState('')
    const [loading, setLoading] = useState(false)
    const router = useRouter()
    const sessionEnded = useSearchParams().get('session') === 'expired'

    // Already signed in: go straight to the inbox. An expired token is
    // cleared by the first API call that gets a 401, so this can't loop.
    useEffect(() => {
        if (getToken()) router.replace('/')
    }, [router])

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault()
        setError('')
        setLoading(true)

        try {
            const { token } = await MailServiceAPI.login(username, password)
            setToken(token)
            router.push('/')
        } catch (err) {
            setError(errorMessage(err))
            setLoading(false)
        }
    }

    return (
        <form onSubmit={handleSubmit} className="space-y-4">
            {sessionEnded && !error && (
                <p className="rounded-md bg-muted px-3 py-2 text-[13px] text-muted-foreground">
                    Your session ended. Sign in again to continue.
                </p>
            )}
            {error && <FormMessage>{error}</FormMessage>}

            <Field label="Username" htmlFor="username">
                <Input
                    id="username"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    autoComplete="username"
                    autoCapitalize="none"
                    autoFocus
                    required
                    className="h-9"
                />
            </Field>

            <Field label="Password" htmlFor="password">
                <Input
                    id="password"
                    type="password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    autoComplete="current-password"
                    required
                    className="h-9"
                />
            </Field>

            <Button type="submit" size="lg" className="w-full" disabled={loading}>
                {loading && <Loader2 className="animate-spin" />}
                Sign in
            </Button>
        </form>
    )
}

// The mark in the corner, the form alone in the middle of the page
export default function LoginPage() {
    return (
        <main className="flex min-h-dvh flex-col bg-sidebar">
            <header className="flex h-14 shrink-0 items-center px-6">
                <Brand />
            </header>

            <div className="flex flex-1 items-center justify-center px-6 pb-24 pt-8">
                <div className="w-full max-w-[340px]">
                    <h1 className="text-xl font-semibold">Sign in to {APP_NAME}</h1>
                    <p className="mt-1.5 text-[13px] text-muted-foreground">Mail for your domains, on your own server.</p>

                    <div className="mt-7">
                        <Suspense>
                            <LoginForm />
                        </Suspense>
                    </div>

                    <p className="mt-6 text-[13px] text-muted-foreground">
                        Need an account? Ask your administrator.
                    </p>
                </div>
            </div>
        </main>
    )
}
