package app.syncsave.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities

/** Tells when the network comes back while the application shows: a console
 *  that wakes up has its screen long before its Wi-Fi. */
class Connection(context: Context, private val back: () -> Unit) {
    private val manager = context.getSystemService(ConnectivityManager::class.java)
    private var callback: ConnectivityManager.NetworkCallback? = null

    /** False when Android knows of no network at all. */
    val there: Boolean get() = runCatching { manager.activeNetwork != null }.getOrDefault(true)

    /** The player may pay for what comes through it, or Android does not tell. */
    val metered: Boolean get() = runCatching { manager.isActiveNetworkMetered }.getOrDefault(true)

    fun watch() {
        if (callback != null) return
        val c = object : ConnectivityManager.NetworkCallback() {
            private var checked = false

            override fun onAvailable(network: Network) {
                checked = false
                back()
            }

            // Android reached the Internet through it: the names resolve now.
            override fun onCapabilitiesChanged(network: Network, capabilities: NetworkCapabilities) {
                val now = capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
                if (now && !checked) back()
                checked = now
            }
        }
        if (runCatching { manager.registerDefaultNetworkCallback(c) }.isSuccess) callback = c
    }

    fun rest() {
        callback?.let { runCatching { manager.unregisterNetworkCallback(it) } }
        callback = null
    }
}
