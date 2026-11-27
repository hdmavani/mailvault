import { NextResponse } from 'next/server'
import type { NextRequest } from 'next/server'

export function middleware(request: NextRequest) {
    const token = request.cookies.get('auth_token')?.value
    const isLoginPage = request.nextUrl.pathname === '/login'

    // If trying to access login page with token, redirect to dashboard
    if (isLoginPage && token) {
        return NextResponse.redirect(new URL('/', request.url))
    }

    // If trying to access protected routes (everything except login and public assets)
    // We'll simplisticly protect everything and exclude public/login
    if (!token && !isLoginPage) {
        // allow public assets
        if (request.nextUrl.pathname.startsWith('/_next') ||
            request.nextUrl.pathname.includes('/api/') || // Optional: allow backend calls if proxied?
            request.nextUrl.pathname.includes('favicon.ico')) {
            return NextResponse.next()
        }

        return NextResponse.redirect(new URL('/login', request.url))
    }

    return NextResponse.next()
}

export const config = {
    matcher: [
        /*
         * Match all request paths except for the ones starting with:
         * - api (API routes)
         * - _next/static (static files)
         * - _next/image (image optimization files)
         * - favicon.ico (favicon file)
         */
        '/((?!api|_next/static|_next/image|favicon.ico).*)',
    ],
}
