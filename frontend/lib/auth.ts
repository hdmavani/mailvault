// The session token lives in a cookie so middleware.ts can gate pages
// server-side; the API itself only accepts it as a bearer header.
const TOKEN_COOKIE = "auth_token";
const TOKEN_MAX_AGE = 60 * 60 * 24; // matches the backend's 24h token lifetime

export function getToken(): string | null {
    if (typeof document === "undefined") return null;
    const match = document.cookie.match(new RegExp(`(?:^|; )${TOKEN_COOKIE}=([^;]+)`));
    return match ? decodeURIComponent(match[1]) : null;
}

export function setToken(token: string) {
    const secure = window.location.protocol === "https:" ? "; Secure" : "";
    document.cookie = `${TOKEN_COOKIE}=${encodeURIComponent(token)}; path=/; max-age=${TOKEN_MAX_AGE}; SameSite=Strict${secure}`;
}

export function clearToken() {
    document.cookie = `${TOKEN_COOKIE}=; path=/; max-age=0; SameSite=Strict`;
}
