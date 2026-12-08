package com.antigravity.mobile.data.service

import okhttp3.ConnectionPool
import okhttp3.Dns
import okhttp3.Interceptor
import okhttp3.Response
import java.net.InetAddress

/**
 * Private-network & reverse-proxy edition DNS delegate.
 * Always uses system DNS directly without probing external Cloudflare edge IPs.
 */
object CloudflareOptimizedDns : Dns {
    fun isCloudflareTunnelHost(hostname: String): Boolean = false

    fun isError1034Body(body: String): Boolean = false

    override fun lookup(hostname: String): List<InetAddress> = Dns.SYSTEM.lookup(hostname)

    fun reportEdgeRestricted(ip: String? = null) {
        // No-op in private-network / reverse-proxy edition.
    }

    fun triggerProbeIfNeeded(force: Boolean = false) {
        // No-op in private-network / reverse-proxy edition.
    }
}

/**
 * Pass-through interceptor kept for binary/source compatibility with OkHttp builder wiring.
 */
class CloudflareEdgeFallbackInterceptor(
    @Suppress("UNUSED_PARAMETER") private val connectionPool: ConnectionPool
) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response = chain.proceed(chain.request())
}
